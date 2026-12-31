package config

import "testing"

func TestLoad(t *testing.T) {
	tests := []struct {
		name, port, dbURL, secret string
		wantPort                  string
		wantErr                   bool
	}{
		{"complete", "9000", "postgres://x", "s", "9000", false},
		{"default port", "", "postgres://x", "s", "8080", false},
		{"no jwt secret", "", "postgres://x", "", "", true},
		{"no db url", "", "", "s", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PORT", tt.port)
			t.Setenv("DB_URL", tt.dbURL)
			t.Setenv("JWT_SECRET", tt.secret)

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && cfg.Port != tt.wantPort {
				t.Errorf("port = %q, want %q", cfg.Port, tt.wantPort)
			}
		})
	}
}
