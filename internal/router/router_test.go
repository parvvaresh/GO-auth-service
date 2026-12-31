package router

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"auth-service/internal/domain"
	"auth-service/internal/handler"
	"auth-service/pkg/token"

	"github.com/gin-gonic/gin"
)

const secret = "test-secret"

type fakeAuth struct{ err error }

func (f fakeAuth) SendOTP(string) error { return f.err }

func (f fakeAuth) Register(phone, _, username, _ string) (string, *domain.User, error) {
	if f.err != nil {
		return "", nil, f.err
	}
	return "tok", &domain.User{ID: 1, Phone: phone, Username: username, PasswordHash: "HASH"}, nil
}

func (f fakeAuth) Login(phone, _ string) (string, *domain.User, error) {
	return f.Register(phone, "", "alice", "")
}

type fakeProfiles struct {
	err    error
	userID *int
}

func (f fakeProfiles) Get(userID int) (*domain.Profile, error) {
	*f.userID = userID
	return &domain.Profile{UserID: userID, FirstName: "Alice"}, f.err
}

func (f fakeProfiles) Update(p *domain.Profile) error {
	*f.userID = p.UserID
	return f.err
}

// call sends a request through the real routes and returns status, body and the
// user ID the profile service was called with.
func call(t *testing.T, serviceErr error, method, path, body, authorization string) (int, string, int) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	var userID int
	r := gin.New()
	SetupRoutes(r,
		handler.NewAuthHandler(fakeAuth{serviceErr}),
		handler.NewProfileHandler(fakeProfiles{serviceErr, &userID}),
		secret)

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if !json.Valid(w.Body.Bytes()) {
		t.Errorf("%s %s: body is not JSON: %q", method, path, w.Body)
	}
	return w.Code, w.Body.String(), userID
}

const (
	sendBody     = `{"phone":"09121234567"}`
	registerBody = `{"phone":"09121234567","code":"123456","username":"alice","password":"secret123"}`
	loginBody    = `{"phone":"09121234567","password":"secret123"}`
	profileBody  = `{"first_name":"Alice","last_name":"Smith"}`
)

func TestAuthRoutes(t *testing.T) {
	errDB := errors.New("pq: secret internal detail")

	tests := []struct {
		name, path, body string
		serviceErr       error
		want             int
	}{
		{"send otp", "/api/auth/send-otp", sendBody, nil, 200},
		{"send otp without phone", "/api/auth/send-otp", `{}`, nil, 400},
		{"send otp bad phone", "/api/auth/send-otp", sendBody, domain.ErrInvalidPhone, 400},
		{"send otp limited", "/api/auth/send-otp", sendBody, domain.ErrTooManyRequests, 429},
		{"send otp db error", "/api/auth/send-otp", sendBody, errDB, 500},

		{"register", "/api/auth/register", registerBody, nil, 201},
		{"register bad json", "/api/auth/register", `{`, nil, 400},
		{"register short password", "/api/auth/register", strings.Replace(registerBody, "secret123", "abc", 1), nil, 400},
		{"register wrong otp", "/api/auth/register", registerBody, domain.ErrInvalidOTP, 400},
		{"register expired otp", "/api/auth/register", registerBody, domain.ErrOTPExpired, 400},
		{"register long password", "/api/auth/register", registerBody, domain.ErrPasswordTooLong, 400},
		{"register phone taken", "/api/auth/register", registerBody, domain.ErrUserExists, 409},
		{"register username taken", "/api/auth/register", registerBody, domain.ErrUsernameTaken, 409},
		{"register db error", "/api/auth/register", registerBody, errDB, 500},

		{"login", "/api/auth/login", loginBody, nil, 200},
		{"login wrong password", "/api/auth/login", loginBody, domain.ErrInvalidCredentials, 401},
		{"login db error", "/api/auth/login", loginBody, errDB, 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body, _ := call(t, tt.serviceErr, http.MethodPost, tt.path, tt.body, "")
			if status != tt.want {
				t.Errorf("status = %d, want %d (%s)", status, tt.want, body)
			}
			if strings.Contains(body, "internal detail") || strings.Contains(body, "HASH") {
				t.Errorf("response leaks internals: %s", body)
			}
		})
	}
}

func TestProfileRoutes(t *testing.T) {
	tok, err := token.GenerateJWT(7, "+989121234567", secret)
	if err != nil {
		t.Fatal(err)
	}
	forged, err := token.GenerateJWT(7, "+989121234567", "other-secret")
	if err != nil {
		t.Fatal(err)
	}
	valid := "Bearer " + tok

	tests := []struct {
		name, method, body, auth string
		serviceErr               error
		want                     int
	}{
		{"get", "GET", "", valid, nil, 200},
		{"get without token", "GET", "", "", nil, 401},
		{"get with wrong scheme", "GET", "", "Basic " + tok, nil, 401},
		{"get with forged token", "GET", "", "Bearer " + forged, nil, 401},
		{"get missing profile", "GET", "", valid, domain.ErrNotFound, 404},
		{"get db error", "GET", "", valid, errors.New("db down"), 500},
		{"update", "PUT", profileBody, valid, nil, 200},
		{"update without token", "PUT", profileBody, "", nil, 401},
		{"update invalid", "PUT", `{"first_name":"A"}`, valid, nil, 400},
		{"update missing profile", "PUT", profileBody, valid, domain.ErrNotFound, 404},
		{"update db error", "PUT", profileBody, valid, errors.New("db down"), 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body, userID := call(t, tt.serviceErr, tt.method, "/api/profile/me", tt.body, tt.auth)
			if status != tt.want {
				t.Errorf("status = %d, want %d (%s)", status, tt.want, body)
			}
			if status == 200 && userID != 7 {
				t.Errorf("profile of user %d was used, want the token's user 7", userID)
			}
			if status == 401 && userID != 0 {
				t.Error("service was called without a valid token")
			}
		})
	}
}
