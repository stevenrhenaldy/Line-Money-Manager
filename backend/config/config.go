package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv             string
	AppPort            string
	StaticDir          string
	CORSAllowedOrigins []string
	// AppBaseURL is the public address of the web app, for links in emails; "" when unknown.
	AppBaseURL     string
	TrustedProxies []string
	JWTSecret      string
	JWTTTL         time.Duration
	MetricsToken   string

	DBHost      string
	DBPort      string
	DBUser      string
	DBPassword  string
	DBName      string
	DBSSLMode   string
	AutoMigrate bool

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	MeiliHost      string
	MeiliMasterKey string

	LineChannelSecret      string
	LineChannelAccessToken string
	LineChannelID          string
	LineLiffID             string
	LineLiffURL            string
	// LineRichMenuID is the light (default) chat menu. LineRichMenuDarkID is the dark one.
	LineRichMenuID     string
	LineRichMenuDarkID string

	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string

	// PhotoDir is the folder photos are kept in; "" switches photos off.
	PhotoDir string

	// MCPEnabled switches on /mcp and the access tokens for it.
	MCPEnabled bool
	// MCPRedirectURIs are extra addresses an assistant may send people back to after sign-in.
	// Claude, ChatGPT and apps on the user's own computer are always allowed.
	MCPRedirectURIs []string

	GeminiAPIKey string
	GeminiModel  string
}

func Load() *Config {
	// Load root .env if present (useful when running from backend/ or repo root)
	_ = godotenv.Load("../.env")
	_ = godotenv.Load(".env")

	jwtHours := getEnvInt("JWT_TTL_HOURS", 24)
	origins := splitCommaList(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173"))
	trustedProxies := splitCommaList(getEnv("TRUSTED_PROXIES", ""))

	return &Config{
		AppEnv:             getEnv("APP_ENV", "development"),
		AppPort:            getEnv("APP_PORT", "8080"),
		StaticDir:          getEnv("STATIC_DIR", "./public"),
		CORSAllowedOrigins: origins,
		AppBaseURL:         appBaseURL(getEnv("APP_BASE_URL", ""), origins),
		TrustedProxies:     trustedProxies,
		JWTSecret:          getEnv("JWT_SECRET", "dev-secret-change-me"),
		JWTTTL:             time.Duration(jwtHours) * time.Hour,
		MetricsToken:       getEnv("METRICS_TOKEN", ""),

		DBHost:      getEnv("DB_HOST", "localhost"),
		DBPort:      getEnv("DB_PORT", "5432"),
		DBUser:      getEnv("DB_USER", "postgres"),
		DBPassword:  getEnv("DB_PASSWORD", "postgres"),
		DBName:      getEnv("DB_NAME", "money_manager"),
		DBSSLMode:   getEnv("DB_SSLMODE", "disable"),
		AutoMigrate: getEnvBool("AUTO_MIGRATE", false),

		RedisAddr:     getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       getEnvInt("REDIS_DB", 0),

		MeiliHost:      getEnv("MEILI_HOST", ""),
		MeiliMasterKey: getEnv("MEILI_MASTER_KEY", ""),

		LineChannelSecret:      getEnv("LINE_CHANNEL_SECRET", ""),
		LineChannelAccessToken: getEnv("LINE_CHANNEL_ACCESS_TOKEN", ""),
		LineChannelID:          getEnv("LINE_CHANNEL_ID", ""),
		LineLiffID:             getEnv("LINE_LIFF_ID", ""),
		LineLiffURL:            getEnv("LINE_LIFF_URL", ""),
		LineRichMenuID:         getEnv("LINE_RICH_MENU_ID", ""),
		LineRichMenuDarkID:     getEnv("LINE_RICH_MENU_DARK_ID", ""),

		SMTPHost:     getEnv("SMTP_HOST", "smtp.gmail.com"),
		SMTPPort:     getEnvInt("SMTP_PORT", 587),
		SMTPUser:     getEnv("SMTP_USER", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", ""),

		PhotoDir: getEnv("PHOTO_DIR", ""),

		MCPEnabled:      getEnvBool("MCP_ENABLED", false),
		MCPRedirectURIs: splitCommaList(getEnv("MCP_REDIRECT_URIS", "")),

		GeminiAPIKey: getEnv("GEMINI_API_KEY", ""),
		GeminiModel:  getEnv("GEMINI_MODEL", "gemini-3.5-flash-lite"),
	}
}

// PhotosEnabled reports whether the server has a place to keep photos.
func (c *Config) PhotosEnabled() bool {
	return c.PhotoDir != ""
}

// AssistantsEnabled reports whether AI assistants may connect to /mcp.
func (c *Config) AssistantsEnabled() bool {
	return c.MCPEnabled
}

func (c *Config) Validate() error {
	for _, p := range c.TrustedProxies {
		if net.ParseIP(p) != nil {
			continue
		}
		if _, _, err := net.ParseCIDR(p); err != nil {
			return fmt.Errorf("config error: invalid TRUSTED_PROXIES entry %q", p)
		}
	}

	if c.AppEnv != "production" {
		return nil
	}

	if c.JWTSecret == "" ||
		c.JWTSecret == "dev-secret-change-me" ||
		c.JWTSecret == "change-me-to-a-long-random-secret" ||
		len(c.JWTSecret) < 32 {
		return errors.New("production config error: JWT_SECRET must be set to a non-default secret of at least 32 characters")
	}

	if c.LineChannelSecret == "" || c.LineChannelSecret == "your-channel-secret" {
		return errors.New("production config error: LINE_CHANNEL_SECRET must be set to a non-default value")
	}

	if c.LineChannelAccessToken == "" || c.LineChannelAccessToken == "your-channel-access-token" {
		return errors.New("production config error: LINE_CHANNEL_ACCESS_TOKEN must be set to a non-default value")
	}

	if c.LineChannelID == "" || c.LineChannelID == "your-login-or-liff-channel-id" {
		return errors.New("production config error: LINE_CHANNEL_ID must be set to a non-default value")
	}

	if c.MetricsToken == "" || len(c.MetricsToken) < 16 {
		return errors.New("production config error: METRICS_TOKEN must be set to at least 16 characters")
	}

	if c.RedisAddr != "" && c.RedisPassword == "" {
		return errors.New("production config error: REDIS_PASSWORD must be set when REDIS_ADDR is configured")
	}

	if c.MeiliHost != "" && len(c.MeiliMasterKey) < 16 {
		return errors.New("production config error: MEILI_MASTER_KEY must be at least 16 characters when MEILI_HOST is configured")
	}

	if len(c.CORSAllowedOrigins) == 0 {
		return errors.New("production config error: CORS_ALLOWED_ORIGINS must not be empty")
	}
	for _, origin := range c.CORSAllowedOrigins {
		if origin == "*" || origin == "http://localhost:5173" {
			return fmt.Errorf("production config error: invalid CORS_ALLOWED_ORIGINS entry %q", origin)
		}
	}

	return nil
}

// Warnings returns non-fatal problems with the production configuration. Unlike Validate, these
// never stop the server from starting, because production auto-updates and a refusal would take
// the running app offline. Warnings never include secret values.
func (c *Config) Warnings() []string {
	if c.AppEnv != "production" {
		return nil
	}
	var warnings []string
	if c.DBPassword == "" || c.DBPassword == "postgres" {
		warnings = append(warnings, "DB_PASSWORD is empty or the default \"postgres\"; set a strong, unique database password")
	}
	return warnings
}

// appBaseURL returns configured without a trailing slash or, when it is empty, the first allowed
// origin, which is the web app's own address in a normal setup. It must never come from a request:
// a forged Host header would put another site's address in our emails.
func appBaseURL(configured string, origins []string) string {
	if configured == "" && len(origins) > 0 {
		configured = origins[0]
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(configured), "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return u.String()
}

func splitCommaList(raw string) []string {
	items := make([]string, 0)
	for _, item := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			items = append(items, trimmed)
		}
	}
	return items
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return fallback
}
