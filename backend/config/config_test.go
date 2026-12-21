package config

import "testing"

func validProductionConfig() Config {
	return Config{
		AppEnv:                 "production",
		JWTSecret:              "0123456789abcdef0123456789abcdef",
		LineChannelSecret:      "line-channel-secret-prod-value",
		LineChannelAccessToken: "line-channel-access-token-prod",
		LineChannelID:          "1234567890",
		MetricsToken:           "metrics-token-16-chars",
		RedisAddr:              "redis:6379",
		RedisPassword:          "redis-prod-password",
		MeiliHost:              "http://meili:7700",
		MeiliMasterKey:         "meili-master-key-16",
		CORSAllowedOrigins:     []string{"https://app.example.com"},
		TrustedProxies:         []string{"10.0.0.1", "192.168.1.0/24"},
	}
}

func TestConfigValidate(t *testing.T) {
	mutate := func(fn func(*Config)) Config {
		c := validProductionConfig()
		fn(&c)
		return c
	}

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
			name: "invalid TrustedProxies rejected in development",
			cfg: Config{
				AppEnv:         "development",
				TrustedProxies: []string{"not-an-ip"},
			},
			wantErr: true,
		},
		{
			name:    "production rejects empty JWT secret",
			cfg:     mutate(func(c *Config) { c.JWTSecret = "" }),
			wantErr: true,
		},
		{
			name:    "production rejects dev default JWT secret",
			cfg:     mutate(func(c *Config) { c.JWTSecret = "dev-secret-change-me" }),
			wantErr: true,
		},
		{
			name:    "production rejects placeholder JWT secret",
			cfg:     mutate(func(c *Config) { c.JWTSecret = "change-me-to-a-long-random-secret" }),
			wantErr: true,
		},
		{
			name:    "production rejects short JWT secret",
			cfg:     mutate(func(c *Config) { c.JWTSecret = "too-short-secret" }),
			wantErr: true,
		},
		{
			name:    "production rejects empty LineChannelSecret",
			cfg:     mutate(func(c *Config) { c.LineChannelSecret = "" }),
			wantErr: true,
		},
		{
			name:    "production rejects placeholder LineChannelSecret",
			cfg:     mutate(func(c *Config) { c.LineChannelSecret = "your-channel-secret" }),
			wantErr: true,
		},
		{
			name:    "production rejects empty LineChannelAccessToken",
			cfg:     mutate(func(c *Config) { c.LineChannelAccessToken = "" }),
			wantErr: true,
		},
		{
			name:    "production rejects placeholder LineChannelAccessToken",
			cfg:     mutate(func(c *Config) { c.LineChannelAccessToken = "your-channel-access-token" }),
			wantErr: true,
		},
		{
			name:    "production rejects empty LineChannelID",
			cfg:     mutate(func(c *Config) { c.LineChannelID = "" }),
			wantErr: true,
		},
		{
			name:    "production rejects placeholder LineChannelID",
			cfg:     mutate(func(c *Config) { c.LineChannelID = "your-login-or-liff-channel-id" }),
			wantErr: true,
		},
		{
			name:    "production rejects short MetricsToken",
			cfg:     mutate(func(c *Config) { c.MetricsToken = "short" }),
			wantErr: true,
		},
		{
			name:    "production rejects empty RedisPassword when RedisAddr set",
			cfg:     mutate(func(c *Config) { c.RedisPassword = "" }),
			wantErr: true,
		},
		{
			name:    "production rejects short MeiliMasterKey when MeiliHost set",
			cfg:     mutate(func(c *Config) { c.MeiliMasterKey = "short" }),
			wantErr: true,
		},
		{
			name:    "production rejects empty CORSAllowedOrigins",
			cfg:     mutate(func(c *Config) { c.CORSAllowedOrigins = nil }),
			wantErr: true,
		},
		{
			name:    "production rejects wildcard CORSAllowedOrigins",
			cfg:     mutate(func(c *Config) { c.CORSAllowedOrigins = []string{"*"} }),
			wantErr: true,
		},
		{
			name:    "production rejects localhost CORSAllowedOrigins",
			cfg:     mutate(func(c *Config) { c.CORSAllowedOrigins = []string{"http://localhost:5173"} }),
			wantErr: true,
		},
		{
			name:    "production accepts valid config",
			cfg:     validProductionConfig(),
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

func TestLoadTrustedProxiesAndAutoMigrate(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("AUTO_MIGRATE", "")
	cfg := Load()
	if len(cfg.TrustedProxies) != 0 {
		t.Fatalf("expected empty TrustedProxies when unset, got %v", cfg.TrustedProxies)
	}
	if cfg.AutoMigrate {
		t.Fatalf("expected AutoMigrate false by default")
	}

	t.Setenv("TRUSTED_PROXIES", " 10.0.0.1 , 192.168.1.0/24 , ")
	t.Setenv("AUTO_MIGRATE", "true")
	cfg = Load()
	if len(cfg.TrustedProxies) != 2 || cfg.TrustedProxies[0] != "10.0.0.1" || cfg.TrustedProxies[1] != "192.168.1.0/24" {
		t.Fatalf("unexpected TrustedProxies: %v", cfg.TrustedProxies)
	}
	if !cfg.AutoMigrate {
		t.Fatalf("expected AutoMigrate true when AUTO_MIGRATE=true")
	}
}

func TestConfigWarnings(t *testing.T) {
	tests := []struct {
		name       string
		appEnv     string
		dbPassword string
		wantWarn   bool
	}{
		{"production with strong password", "production", "s3cure-db-pass", false},
		{"production with default password", "production", "postgres", true},
		{"production with empty password", "production", "", true},
		{"development with default password", "development", "postgres", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := validProductionConfig()
			c.AppEnv = tc.appEnv
			c.DBPassword = tc.dbPassword
			warnings := c.Warnings()
			if tc.wantWarn && len(warnings) == 0 {
				t.Fatal("expected a warning")
			}
			if !tc.wantWarn && len(warnings) != 0 {
				t.Fatalf("unexpected warnings: %v", warnings)
			}
		})
	}
}

func TestConfigWarningsDoNotFailValidate(t *testing.T) {
	c := validProductionConfig()
	c.DBPassword = "postgres"
	if err := c.Validate(); err != nil {
		t.Fatalf("Validate() must not reject a default DB password in production: %v", err)
	}
	if len(c.Warnings()) == 0 {
		t.Fatal("expected a warning for the default DB password")
	}
}

func TestAppBaseURL(t *testing.T) {
	origins := []string{"https://money.example.com", "https://liff.line.me"}
	cases := []struct {
		name, configured, want string
		origins                []string
	}{
		{"configured wins", "https://app.example.com/", "https://app.example.com", origins},
		{"first origin by default", "", "https://money.example.com", origins},
		{"nothing known", "", "", nil},
		{"not a web address", "javascript:alert(1)", "", origins},
		{"no host", "https://", "", origins},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := appBaseURL(tc.configured, tc.origins); got != tc.want {
				t.Errorf("appBaseURL(%q) = %q, want %q", tc.configured, got, tc.want)
			}
		})
	}
}
