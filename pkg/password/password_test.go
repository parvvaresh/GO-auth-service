package password

import (
	"errors"
	"strings"
	"testing"
)

func TestHashAndCheck(t *testing.T) {
	hash, err := Hash("secret123")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "secret123" {
		t.Fatal("password was stored in plain text")
	}
	if err := Check(hash, "secret123"); err != nil {
		t.Errorf("correct password rejected: %v", err)
	}
	if err := Check(hash, "wrong"); err == nil {
		t.Error("wrong password accepted")
	}
}

func TestLengthLimitCountsBytes(t *testing.T) {
	longest := strings.Repeat("a", MaxBytes)
	hash, err := Hash(longest)
	if err != nil {
		t.Fatalf("72 bytes should be accepted: %v", err)
	}
	if err := Check(hash, longest+"x"); !errors.Is(err, ErrTooLong) {
		t.Errorf("Check with 73 bytes = %v, want ErrTooLong", err)
	}
	if _, err := Hash(strings.Repeat("س", 37)); !errors.Is(err, ErrTooLong) {
		t.Errorf("Hash with 37 two-byte letters = %v, want ErrTooLong", err)
	}
}
