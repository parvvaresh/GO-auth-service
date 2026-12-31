package phone

import "testing"

func TestNormalize(t *testing.T) {
	valid := map[string]string{
		"09121234567":      "+989121234567",
		"9121234567":       "+989121234567",
		"989121234567":     "+989121234567",
		"00989121234567":   "+989121234567",
		"+989121234567":    "+989121234567",
		"0912 123-4567":    "+989121234567",
		"+14155552671":     "+14155552671",
		"+44 7911 123456 ": "+447911123456",
	}
	for in, want := range valid {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	for _, in := range []string{"", "abcdefghij", "0912123456", "091212345678", "02112345678", "+98123", "+0123456789", "0912123456a"} {
		if got, err := Normalize(in); err == nil {
			t.Errorf("Normalize(%q) = %q, want an error", in, got)
		}
	}
}
