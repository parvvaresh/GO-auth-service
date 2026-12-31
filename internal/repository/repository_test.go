package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"auth-service/internal/domain"

	_ "github.com/lib/pq"
)

const phoneA = "+989121234567"

var noLimits = domain.OTPLimits{MaxPerWindow: 1000}

// newDB applies the given SQL files in a schema of its own, dropped after the
// test. The connections use Tehran time, to catch time zone mistakes.
func newDB(t *testing.T, files ...string) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })

	schema := fmt.Sprintf("auth_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	q.Set("timezone", "Asia/Tehran")
	u.RawQuery = q.Encode()

	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	for _, f := range files {
		execFile(t, db, f)
	}
	return db
}

func execFile(t *testing.T, db *sql.DB, file string) {
	t.Helper()
	script, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(script)); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
}

const schemaFile = "../../migrations/migrations.sql"

func saveOTP(t *testing.T, r *OTPRepository, phone, code string) *domain.OTPCode {
	t.Helper()
	if err := r.Save(phone, code, time.Now().Add(2*time.Minute), noLimits); err != nil {
		t.Fatal(err)
	}
	o, err := r.ConsumeAttempt(phone, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestOTPExpirySurvivesTimeZones(t *testing.T) {
	r := NewOTPRepository(newDB(t, schemaFile))

	for _, zone := range []*time.Location{time.UTC, time.FixedZone("Tehran", 12600), time.FixedZone("NY", -18000)} {
		want := time.Now().Add(2 * time.Minute).In(zone)
		if err := r.Save(phoneA, "111111", want, noLimits); err != nil {
			t.Fatal(err)
		}
		o, err := r.ConsumeAttempt(phoneA, 5)
		if err != nil {
			t.Fatal(err)
		}
		if diff := o.ExpiresAt.Sub(want).Abs(); diff > time.Millisecond {
			t.Errorf("%v: expiry moved by %v", zone, diff)
		}
	}
}

func TestOTPAttemptsAreLimited(t *testing.T) {
	r := NewOTPRepository(newDB(t, schemaFile))
	if err := r.Save(phoneA, "111111", time.Now().Add(time.Minute), noLimits); err != nil {
		t.Fatal(err)
	}

	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := r.ConsumeAttempt(phoneA, 5)
			if err == nil {
				ok.Add(1)
			} else if !errors.Is(err, domain.ErrNotFound) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 5 {
		t.Errorf("%d parallel attempts allowed, want 5", ok.Load())
	}
}

func TestOnlyNewestOTPIsActive(t *testing.T) {
	db := newDB(t, schemaFile)
	r := NewOTPRepository(db)
	saveOTP(t, r, phoneA, "111111")
	newest := saveOTP(t, r, phoneA, "222222")
	if newest.Code != "222222" {
		t.Fatalf("got code %s, want the newest", newest.Code)
	}

	if _, err := db.Exec(`UPDATE otp_codes SET used = TRUE WHERE id = $1`, newest.ID); err != nil {
		t.Fatal(err)
	}
	if o, err := r.ConsumeAttempt(phoneA, 5); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("an older code became active again: %+v, %v", o, err)
	}
}

func TestOTPSendLimits(t *testing.T) {
	db := newDB(t, schemaFile)
	r := NewOTPRepository(db)
	limits := domain.OTPLimits{Cooldown: time.Minute, Window: time.Hour, MaxPerWindow: 3}
	save := func(phone string) error {
		return r.Save(phone, "111111", time.Now().Add(time.Minute), limits)
	}
	age := func(d string) {
		t.Helper()
		if _, err := db.Exec(`UPDATE otp_codes SET created_at = created_at - $1::interval`, d); err != nil {
			t.Fatal(err)
		}
	}

	// Parallel requests: only one may pass the cooldown.
	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := save(phoneA)
			if err == nil {
				ok.Add(1)
			} else if !errors.Is(err, domain.ErrTooManyRequests) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatalf("%d parallel codes were saved, want 1", ok.Load())
	}

	if err := save("+989120000000"); err != nil {
		t.Errorf("another phone was limited too: %v", err)
	}
	for i := 0; i < 2; i++ {
		age("2 minutes")
		if err := save(phoneA); err != nil {
			t.Fatalf("after the cooldown: %v", err)
		}
	}
	age("2 minutes")
	if err := save(phoneA); !errors.Is(err, domain.ErrTooManyRequests) {
		t.Errorf("fourth code within the hour: err = %v", err)
	}
	age("1 hour")
	if err := save(phoneA); err != nil {
		t.Errorf("after the window: %v", err)
	}
}

func TestRegister(t *testing.T) {
	db := newDB(t, schemaFile)
	users, otps, profiles := NewUserRepository(db), NewOTPRepository(db), NewProfileRepository(db)

	code := saveOTP(t, otps, phoneA, "111111")
	u := &domain.User{Phone: phoneA, Username: "alice", PasswordHash: "h", IsPhoneVerified: true}
	if err := users.Register(u, code.ID); err != nil {
		t.Fatal(err)
	}

	found, err := users.FindByPhone(phoneA)
	if err != nil || found.ID != u.ID || found.Username != "alice" {
		t.Fatalf("FindByPhone = %+v, %v", found, err)
	}
	if _, err := profiles.GetByUserID(u.ID); err != nil {
		t.Errorf("profile was not created: %v", err)
	}

	reuse := &domain.User{Phone: "+989120000001", Username: "bob", PasswordHash: "h"}
	if err := users.Register(reuse, code.ID); !errors.Is(err, domain.ErrInvalidOTP) {
		t.Errorf("reused otp: err = %v", err)
	}

	next := saveOTP(t, otps, phoneA, "222222")
	samePhone := &domain.User{Phone: phoneA, Username: "carol", PasswordHash: "h"}
	if err := users.Register(samePhone, next.ID); !errors.Is(err, domain.ErrUserExists) {
		t.Errorf("same phone: err = %v", err)
	}
	sameName := &domain.User{Phone: "+989120000002", Username: "alice", PasswordHash: "h"}
	if err := users.Register(sameName, next.ID); !errors.Is(err, domain.ErrUsernameTaken) {
		t.Errorf("same username: err = %v", err)
	}
	if o, err := otps.ConsumeAttempt(phoneA, 1000); err != nil || o.ID != next.ID {
		t.Errorf("a failed registration used up the code: %+v, %v", o, err)
	}
}

func TestRegisterRollsBackWhenProfileFails(t *testing.T) {
	db := newDB(t, schemaFile)
	users, otps := NewUserRepository(db), NewOTPRepository(db)
	code := saveOTP(t, otps, phoneA, "111111")
	if _, err := db.Exec(`ALTER TABLE profiles ADD CONSTRAINT broken CHECK (user_id < 0)`); err != nil {
		t.Fatal(err)
	}

	u := &domain.User{Phone: phoneA, Username: "alice", PasswordHash: "h"}
	if err := users.Register(u, code.ID); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := users.FindByPhone(phoneA); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a user without a profile was left behind: err = %v", err)
	}
	if _, err := otps.ConsumeAttempt(phoneA, 1000); err != nil {
		t.Errorf("the code cannot be retried: %v", err)
	}
}

func TestProfile(t *testing.T) {
	db := newDB(t, schemaFile)
	users, otps, profiles := NewUserRepository(db), NewOTPRepository(db), NewProfileRepository(db)
	u := &domain.User{Phone: phoneA, Username: "alice", PasswordHash: "h"}
	if err := users.Register(u, saveOTP(t, otps, phoneA, "111111").ID); err != nil {
		t.Fatal(err)
	}

	if err := profiles.Update(&domain.Profile{UserID: u.ID, FirstName: "علی", LastName: "رضایی", Bio: "hi"}); err != nil {
		t.Fatal(err)
	}
	p, err := profiles.GetByUserID(u.ID)
	if err != nil || p.FirstName != "علی" || p.LastName != "رضایی" || p.Bio != "hi" {
		t.Errorf("profile = %+v, %v", p, err)
	}

	if err := profiles.Update(&domain.Profile{UserID: 999}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("update of a missing profile: err = %v", err)
	}
	if _, err := profiles.GetByUserID(999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("get of a missing profile: err = %v", err)
	}
}

func TestUpgradeMigration(t *testing.T) {
	db := newDB(t)
	// The tables as the first version of migrations.sql created them.
	if _, err := db.Exec(`
	CREATE TABLE users (
		id SERIAL PRIMARY KEY, phone VARCHAR(20) NOT NULL UNIQUE, username VARCHAR(50) NOT NULL UNIQUE,
		password_hash TEXT NOT NULL, is_phone_verified BOOLEAN NOT NULL DEFAULT TRUE,
		created_at TIMESTAMP NOT NULL DEFAULT NOW());
	CREATE TABLE otp_codes (
		id SERIAL PRIMARY KEY, phone VARCHAR(20) NOT NULL, code VARCHAR(6) NOT NULL,
		expires_at TIMESTAMP NOT NULL, used BOOLEAN NOT NULL DEFAULT FALSE,
		created_at TIMESTAMP NOT NULL DEFAULT NOW());
	INSERT INTO users(phone, username, password_hash) VALUES
		('09121234567', 'a', 'h'), ('00989121234568', 'b', 'h'), ('+989121234569', 'c', 'h'), ('+14155552671', 'd', 'h');
	INSERT INTO otp_codes(phone, code, expires_at) VALUES ('09121234567', '111111', NOW());
	`); err != nil {
		t.Fatal(err)
	}

	execFile(t, db, "../../migrations/002_otp_limits.sql")

	users := NewUserRepository(db)
	for phone, name := range map[string]string{
		"+989121234567": "a", "+989121234568": "b", "+989121234569": "c", "+14155552671": "d",
	} {
		if u, err := users.FindByPhone(phone); err != nil || u.Username != name {
			t.Errorf("FindByPhone(%s) = %+v, %v", phone, u, err)
		}
	}
	saveOTP(t, NewOTPRepository(db), phoneA, "222222")
}
