package config

import "testing"

func TestConfigValidate(t *testing.T) {
	validJWTSecret := "0123456789abcdef0123456789abcdef" // 32 chars
	validLineSecret := "line-channel-secret-prod-value"

	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{
			name: "development allows default secrets",
			cfg: Config{
				AppEnv:            "development",
				JWTSecret:         "dev-secret-change-me",
				LineChannelSecret: "",
			},
			wantErr: false,
		},
		{
			name: "production rejects empty JWT secret",
			cfg: Config{
				AppEnv:            "production",
				JWTSecret:         "",
				LineChannelSecret: validLineSecret,
			},
			wantErr: true,
		},
		{
			name: "production rejects dev default JWT secret",
			cfg: Config{
				AppEnv:            "production",
				JWTSecret:         "dev-secret-change-me",
				LineChannelSecret: validLineSecret,
			},
			wantErr: true,
		},
		{
			name: "production rejects placeholder JWT secret",
			cfg: Config{
				AppEnv:            "production",
				JWTSecret:         "change-me-to-a-long-random-secret",
				LineChannelSecret: validLineSecret,
			},
			wantErr: true,
		},
		{
			name: "production rejects short JWT secret",
			cfg: Config{
				AppEnv:            "production",
				JWTSecret:         "too-short-secret",
				LineChannelSecret: validLineSecret,
			},
			wantErr: true,
		},
		{
			name: "production rejects empty LineChannelSecret",
			cfg: Config{
				AppEnv:            "production",
				JWTSecret:         validJWTSecret,
				LineChannelSecret: "",
			},
			wantErr: true,
		},
		{
			name: "production rejects placeholder LineChannelSecret",
			cfg: Config{
				AppEnv:            "production",
				JWTSecret:         validJWTSecret,
				LineChannelSecret: "your-channel-secret",
			},
			wantErr: true,
		},
		{
			name: "production accepts valid 32+ char JWT secret and non-default LineChannelSecret",
			cfg: Config{
				AppEnv:            "production",
				JWTSecret:         validJWTSecret,
				LineChannelSecret: validLineSecret,
			},
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.wantErr && err == nil {
				t.Fatalf("expected validation error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("expected no validation error, got: %v", err)
			}
		})
	}
}

func TestLoadTrustedProxies(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "")
	cfg := Load()
	if len(cfg.TrustedProxies) != 0 {
		t.Fatalf("expected empty TrustedProxies when unset, got %v", cfg.TrustedProxies)
	}

	t.Setenv("TRUSTED_PROXIES", " 10.0.0.1 , 192.168.1.0/24 , ")
	cfg = Load()
	if len(cfg.TrustedProxies) != 2 || cfg.TrustedProxies[0] != "10.0.0.1" || cfg.TrustedProxies[1] != "192.168.1.0/24" {
		t.Fatalf("unexpected TrustedProxies: %v", cfg.TrustedProxies)
	}
}
