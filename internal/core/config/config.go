package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	App        AppConfig
	Server     ServerConfig
	Database   DatabaseConfig
	Security   SecurityConfig
	RateLimit  RateLimitConfig
	Redis      RedisConfig
	Cloudflare CloudflareConfig
	Telegram   TelegramConfig
	Knock      KnockConfig
	GeoIP      GeoIPConfig
	CORS       CORSConfig
	Scheduler  SchedulerConfig
	Tasks      TasksConfig
	LMS        LMSConfig
	LLM        LLMConfig
}

type AppConfig struct {
	Name    string
	Version string
	Env     string
}

type ServerConfig struct {
	Host         string
	Port         string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

type DatabaseConfig struct {
	MongoDBConfig  MongoDBConfig
	PostgresConfig PostgresConfig
}

type MongoDBConfig struct {
	URI      string
	Host     string
	Port     string
	Username string
	Password string
	DBName   string
}

type PostgresConfig struct {
	DSN string
}

type SecurityConfig struct {
	JWTConfig     JWTConfig
	KeyManagement KeyManagementConfig
	Argon2ID      Argon2IDConfig
}

type Argon2IDConfig struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	KeyLen      uint32
	SaltLen     int
}

type JWTConfig struct {
	// SecretKey is intentionally absent — signing key is fetched from Vault KV at bootstrap.
	AccessTokenExpiresIn  int
	RefreshTokenExpiresIn int
	Issuer                string
}

type RedisConfig struct {
	Address  string
	Password string
	DB       int
}

type CloudflareConfig struct {
	APIToken  string
	ZoneID    string
	WAFRuleID string
}

type TelegramConfig struct {
	BotToken string
	ChatID   int64
}

type KnockConfig struct {
	SignatureWindowSecs int
}

type GeoIPConfig struct {
	DBPath string
}

// CORSConfig holds allowed frontend origins for cross-origin requests with credentials.
// Empty by default — CORS is opt-in via CORS_ALLOWED_ORIGINS, meant for local dev where the
// frontend dev server and the API run on different ports. In production, prefer a same-origin
// reverse proxy over CORS whenever possible.
type CORSConfig struct {
	AllowedOrigins []string
}

type KeyManagementConfig struct {
	VaultAddress string
	VaultToken   string
	KeyTTL       time.Duration
}

type RateLimitConfig struct {
	RequestsPerMinuteGlobal  int
	RequestsPerMinuteTrusted int
}

type SchedulerConfig struct {
	BaseTimezone        string // IANA tz used only to decide "what day is today" for the nightly job
	MaterializationHour int    // local hour (0-23) the nightly job fires
}

type TasksConfig struct {
	HorizonDays int // rolling materialization horizon for recurring occurrences
}

// LMSConfig holds the Canvas LMS integration settings. BaseURL is the
// Canvas host; the access token is NOT here — it is fetched from Vault KV
// secret/fortis/lms-token at bootstrap, and its absence disables the
// integration entirely (the app still boots).
type LMSConfig struct {
	BaseURL string
}

// LLMConfig holds the LLM provider used by the macros natural-language parse
// endpoint. Provider-neutral: APIKey empty ⇒ the /parse endpoint is disabled
// (503) and the app still boots. Env-sourced like the Telegram/Cloudflare
// tokens — never persisted in Mongo, never sent to the browser.
type LLMConfig struct {
	Provider string // "gemini" (default)
	Model    string // provider default when empty
	APIKey   string
}

func LoadConfig() *Config {
	cfg := &Config{
		App: AppConfig{
			Name:    getEnv("APP_NAME", "Fortis"),
			Version: getEnv("APP_VERSION", "1.0.0"),
			Env:     getEnv("APP_ENV", "development"),
		},
		Server: ServerConfig{
			Port:         getEnv("SERVER_PORT", "3001"),
			Host:         getEnv("SERVER_HOST", "localhost"),
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 15 * time.Second,
		},
		Database: DatabaseConfig{
			MongoDBConfig: MongoDBConfig{
				URI:      getEnv("DATABASE_URI", "mongodb://localhost:27017"),
				Host:     getEnv("DATABASE_HOST", "localhost"),
				Port:     getEnv("DATABASE_PORT", "27017"),
				Username: getEnv("DATABASE_USERNAME", "admin"),
				Password: getEnv("DATABASE_PASSWORD", "admin"),
				DBName:   getEnv("DATABASE_NAME", "fortis"),
			},
		},
		Security: SecurityConfig{
			JWTConfig: JWTConfig{
				AccessTokenExpiresIn:  getEnvAsInt("JWT_ACCESS_TOKEN_EXPIRES_IN", 15*60),        // seconds (15 minutes)
				RefreshTokenExpiresIn: getEnvAsInt("JWT_REFRESH_TOKEN_EXPIRES_IN", 10*24*60*60), // seconds (10 days)
				Issuer:                getEnv("JWT_ISSUER", "fortis"),
			},
			KeyManagement: KeyManagementConfig{
				VaultAddress: getEnv("VAULT_ADDRESS", "http://127.0.0.1:8200"),
				VaultToken:   getEnv("VAULT_TOKEN", ""),
				KeyTTL:       10 * time.Minute,
			},
			Argon2ID: Argon2IDConfig{
				Memory:      64 * 1024,
				Iterations:  3,
				Parallelism: 4,
				KeyLen:      32,
				SaltLen:     16,
			},
		},
		RateLimit: RateLimitConfig{
			RequestsPerMinuteGlobal:  getEnvAsInt("RATE_LIMIT_GLOBAL", 100),
			RequestsPerMinuteTrusted: getEnvAsInt("RATE_LIMIT_TRUSTED", 1000),
		},
		Redis: RedisConfig{
			Address:  getEnv("REDIS_ADDRESS", "localhost:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       getEnvAsInt("REDIS_DB", 0),
		},
		Cloudflare: CloudflareConfig{
			APIToken:  getEnv("CF_API_TOKEN", ""),
			ZoneID:    getEnv("CF_ZONE_ID", ""),
			WAFRuleID: getEnv("CF_WAF_RULE_ID", ""),
		},
		Telegram: TelegramConfig{
			BotToken: getEnv("TELEGRAM_BOT_TOKEN", ""),
			ChatID:   int64(getEnvAsInt("TELEGRAM_CHAT_ID", 0)),
		},
		Knock: KnockConfig{
			SignatureWindowSecs: getEnvAsInt("KNOCK_SIGNATURE_WINDOW_SECS", 30),
		},
		GeoIP: GeoIPConfig{
			DBPath: getEnv("GEOIP_DB_PATH", "data/GeoLite2-Country.mmdb"),
		},
		CORS: CORSConfig{
			AllowedOrigins: getEnvAsList("CORS_ALLOWED_ORIGINS", []string{"http://localhost:3000"}),
		},
		Scheduler: SchedulerConfig{
			BaseTimezone:        getEnv("SCHEDULER_BASE_TIMEZONE", "UTC"),
			MaterializationHour: getEnvAsInt("SCHEDULER_MATERIALIZATION_HOUR", 2),
		},
		Tasks: TasksConfig{
			HorizonDays: getEnvAsInt("TASKS_HORIZON_DAYS", 30),
		},
		LMS: LMSConfig{
			BaseURL: getEnv("LMS_BASE_URL", "https://canvas.instructure.com"),
		},
		LLM: LLMConfig{
			Provider: getEnv("LLM_PROVIDER", "gemini"),
			Model:    getEnv("LLM_MODEL", ""),
			APIKey:   getEnv("LLM_API_KEY", ""),
		},
	}
	return cfg
}

func getEnv(key string, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func getEnvAsList(key string, defaultValue []string) []string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	if len(result) == 0 {
		return defaultValue
	}
	return result
}

func getEnvAsInt(key string, defaultValue int) int {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	intValue, err := strconv.Atoi(value)
	if err != nil {
		return defaultValue
	}
	return intValue
}

func (cfg *Config) GetMongoDBURI() string {
	return cfg.Database.MongoDBConfig.URI
}

func (cfg *Config) GetMongoDBName() string {
	if cfg == nil || cfg.Database.MongoDBConfig.DBName == "" {
		return "fortis" // default database name if not set
	}
	return cfg.Database.MongoDBConfig.DBName
}

func IsProduction(cfg *Config) bool {
	if cfg == nil || cfg.App.Env == "" {
		return false // default to development if not set
	}
	return cfg.App.Env == "production"
}
