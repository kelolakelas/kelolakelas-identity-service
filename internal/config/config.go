package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

type Config struct {
	DatabaseURL                string `mapstructure:"DATABASE_URL"`
	DBHost                     string `mapstructure:"DB_HOST"`
	DBPort                     string `mapstructure:"DB_PORT"`
	DBSSLMode                  string `mapstructure:"DB_SSLMODE"`
	DBChannelBinding           string `mapstructure:"DB_CHANNEL_BINDING"`
	DBUser                     string `mapstructure:"DB_USER"`
	DBPassword                 string `mapstructure:"DB_PASSWORD"`
	DBName                     string `mapstructure:"DB_NAME"`
	RedisHost                  string `mapstructure:"REDIS_HOST"`
	RedisPort                  string `mapstructure:"REDIS_PORT"`
	RedisUsername              string `mapstructure:"REDIS_USERNAME"`
	RedisPassword              string `mapstructure:"REDIS_PASSWORD"`
	RedisTLS                   bool   `mapstructure:"REDIS_TLS"`
	RedisDB                    int    `mapstructure:"REDIS_DB"`
	JWTSecret                  string `mapstructure:"JWT_SECRET"`
	PlatformFactorKey          string `mapstructure:"PLATFORM_FACTOR_KEY"`
	Port                       string `mapstructure:"PORT"`
	AppURL                     string `mapstructure:"APP_URL"`
	ResendBaseURL              string `mapstructure:"RESEND_BASE_URL"`
	ResendAPIKey               string `mapstructure:"RESEND_API_KEY"`
	ResendFromEmail            string `mapstructure:"RESEND_FROM_EMAIL"`
	PasswordResetTTLMinutes    int    `mapstructure:"PASSWORD_RESET_TTL_MINUTES"`
	LoginFailureThreshold      int    `mapstructure:"LOGIN_FAILURE_THRESHOLD"`
	LoginLockoutMinutes        int    `mapstructure:"LOGIN_LOCKOUT_MINUTES"`
	GoogleMapsAPIKey           string `mapstructure:"GOOGLE_MAPS_API_KEY"`
	GoogleMapsGeocodingEnabled bool   `mapstructure:"GOOGLE_MAPS_GEOCODING_ENABLED"`
	GoogleMapsTimeoutSeconds   int    `mapstructure:"GOOGLE_MAPS_TIMEOUT_SECONDS"`

	// PermissionRequireTenantID closes the ADR 0002 transition window for the internal
	// CheckPermission contract. While false (default) identity still answers callers that
	// send only role_id and permission; once every caller sends tenant_id, enabling this
	// makes tenant_id mandatory and rejects requests that omit it.
	PermissionRequireTenantID bool `mapstructure:"PERMISSION_REQUIRE_TENANT_ID"`

	// ServerReadHeaderTimeout, ServerReadTimeout, ServerWriteTimeout and ServerIdleTimeout
	// configure the HTTP server in seconds. ServerShutdownTimeout bounds how long HTTP and
	// gRPC may drain in-flight work after SIGINT/SIGTERM before they are stopped forcibly.
	ServerReadHeaderTimeout int `mapstructure:"SERVER_READ_HEADER_TIMEOUT_SECONDS"`
	ServerReadTimeout       int `mapstructure:"SERVER_READ_TIMEOUT_SECONDS"`
	ServerWriteTimeout      int `mapstructure:"SERVER_WRITE_TIMEOUT_SECONDS"`
	ServerIdleTimeout       int `mapstructure:"SERVER_IDLE_TIMEOUT_SECONDS"`
	ServerShutdownTimeout   int `mapstructure:"SERVER_SHUTDOWN_TIMEOUT_SECONDS"`
}

// Defaults for the server timeouts, in seconds. The HTTP values follow the gateway. A
// zero, negative, or unset value uses the default; zero never disables a bound.
const (
	// DefaultServerReadHeaderTimeout closes a connection that stalls before sending its
	// headers (slowloris).
	DefaultServerReadHeaderTimeout = 5
	// DefaultServerReadTimeout bounds reading the whole request, body included.
	DefaultServerReadTimeout = 30
	// DefaultServerWriteTimeout stays above the slowest outbound call a request makes
	// (Resend 10s, geocoding GOOGLE_MAPS_TIMEOUT_SECONDS) so a slow but healthy response is
	// not cut by the server itself.
	DefaultServerWriteTimeout = 60
	// DefaultServerIdleTimeout bounds how long a kept-alive connection may sit idle.
	DefaultServerIdleTimeout = 120
	// DefaultServerShutdownTimeout lets a request that has just started a 10-second
	// outbound call finish, while staying inside a typical 30-second termination grace
	// period.
	DefaultServerShutdownTimeout = 15
)

// maxDurationSeconds is the largest number of seconds a time.Duration can hold.
const maxDurationSeconds = int(int64(1<<63-1) / int64(time.Second))

func LoadConfig() (Config, error) {
	// Load using godotenv just to make sure OS environment is populated,
	// though Viper's AutomaticEnv also works.
	if err := godotenv.Load(); err != nil {
		slog.Warn("No .env file found by godotenv")
	}

	viper.SetConfigFile(".env")
	if err := viper.ReadInConfig(); err != nil {
		if !os.IsNotExist(err) {
			return Config{}, err
		}
		slog.Warn("No .env file found by Viper, using system environment variables")
	}

	viper.AutomaticEnv()
	for _, key := range []string{
		"DATABASE_URL", "DB_HOST", "DB_PORT", "DB_SSLMODE", "DB_CHANNEL_BINDING", "DB_USER", "DB_PASSWORD", "DB_NAME",
		"REDIS_HOST", "REDIS_PORT", "REDIS_USERNAME", "REDIS_PASSWORD", "REDIS_TLS", "REDIS_DB", "JWT_SECRET", "PLATFORM_FACTOR_KEY", "PORT", "APP_URL",
		"RESEND_BASE_URL", "RESEND_API_KEY", "RESEND_FROM_EMAIL", "PASSWORD_RESET_TTL_MINUTES", "LOGIN_FAILURE_THRESHOLD", "LOGIN_LOCKOUT_MINUTES", "GOOGLE_MAPS_API_KEY", "GOOGLE_MAPS_GEOCODING_ENABLED", "GOOGLE_MAPS_TIMEOUT_SECONDS",
		"PERMISSION_REQUIRE_TENANT_ID",
		"SERVER_READ_HEADER_TIMEOUT_SECONDS", "SERVER_READ_TIMEOUT_SECONDS", "SERVER_WRITE_TIMEOUT_SECONDS",
		"SERVER_IDLE_TIMEOUT_SECONDS", "SERVER_SHUTDOWN_TIMEOUT_SECONDS",
	} {
		if err := viper.BindEnv(key); err != nil {
			return Config{}, err
		}
	}

	var parsedRedisTLS bool
	if redisTLS := viper.GetString("REDIS_TLS"); redisTLS != "" {
		var err error
		parsedRedisTLS, err = strconv.ParseBool(redisTLS)
		if err != nil {
			return Config{}, fmt.Errorf("REDIS_TLS must be a boolean: %w", err)
		}
	}
	resetTTL := 60
	if raw := viper.GetString("PASSWORD_RESET_TTL_MINUTES"); raw != "" {
		var err error
		resetTTL, err = strconv.Atoi(raw)
		if err != nil || resetTTL <= 0 || int64(resetTTL) > int64((1<<63-1)/int64(time.Minute)) {
			return Config{}, fmt.Errorf("PASSWORD_RESET_TTL_MINUTES must be a positive integer that fits a duration")
		}
	}
	// Defaults: lock an account after five consecutive failures for 15 minutes.
	loginThreshold, err := positiveConfigInt("LOGIN_FAILURE_THRESHOLD", 5)
	if err != nil {
		return Config{}, err
	}
	loginMinutes, err := positiveConfigInt("LOGIN_LOCKOUT_MINUTES", 15)
	if err != nil || int64(loginMinutes) > int64((1<<63-1)/int64(time.Minute)) {
		return Config{}, fmt.Errorf("LOGIN_LOCKOUT_MINUTES must be a positive integer that fits a duration")
	}
	parsedRedisDB := 0
	if redisDB := viper.GetString("REDIS_DB"); redisDB != "" {
		var err error
		parsedRedisDB, err = strconv.Atoi(redisDB)
		if err != nil || parsedRedisDB < 0 {
			return Config{}, fmt.Errorf("REDIS_DB must be a non-negative integer")
		}
	}

	var config Config
	if err := viper.Unmarshal(&config); err != nil {
		return Config{}, err
	}
	config.RedisTLS = parsedRedisTLS
	config.RedisDB = parsedRedisDB
	config.PasswordResetTTLMinutes = resetTTL
	config.LoginFailureThreshold = loginThreshold
	config.LoginLockoutMinutes = loginMinutes
	config.GoogleMapsGeocodingEnabled = viper.GetBool("GOOGLE_MAPS_GEOCODING_ENABLED")
	config.GoogleMapsTimeoutSeconds = viper.GetInt("GOOGLE_MAPS_TIMEOUT_SECONDS")
	if err := applyDatabaseURL(&config); err != nil {
		return Config{}, err
	}

	// Default fallback values
	if config.DBHost == "" {
		config.DBHost = "localhost"
	}
	if config.DBPort == "" {
		config.DBPort = "5432"
	}
	if strings.TrimSpace(config.JWTSecret) == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	if config.DBUser == "" {
		config.DBUser = "postgres"
	}
	if config.DBPassword == "" {
		config.DBPassword = "postgres"
	}
	if config.DBName == "" {
		config.DBName = "kelolakelas_identity"
	}
	if config.Port == "" {
		config.Port = "8080"
	}
	if config.DBSSLMode == "" {
		config.DBSSLMode = "disable"
	}
	if config.DBChannelBinding == "" {
		config.DBChannelBinding = "disable"
	}
	if err := validateChannelBinding(config.DBChannelBinding); err != nil {
		return Config{}, err
	}
	if config.RedisUsername == "" {
		config.RedisUsername = "default"
	}
	if config.AppURL == "" {
		config.AppURL = "http://localhost:3000"
	}
	if config.GoogleMapsTimeoutSeconds <= 0 {
		config.GoogleMapsTimeoutSeconds = 5
	}
	if err := applyServerTimeouts(&config); err != nil {
		return Config{}, err
	}

	config.ResendBaseURL, err = ResendBaseURL(config.ResendBaseURL)
	if err != nil {
		return Config{}, err
	}
	return config, nil
}

// applyServerTimeouts replaces non-positive server timeouts with their defaults and rejects
// values too large to become a time.Duration.
func applyServerTimeouts(config *Config) error {
	for _, timeout := range []struct {
		key      string
		value    *int
		fallback int
	}{
		{"SERVER_READ_HEADER_TIMEOUT_SECONDS", &config.ServerReadHeaderTimeout, DefaultServerReadHeaderTimeout},
		{"SERVER_READ_TIMEOUT_SECONDS", &config.ServerReadTimeout, DefaultServerReadTimeout},
		{"SERVER_WRITE_TIMEOUT_SECONDS", &config.ServerWriteTimeout, DefaultServerWriteTimeout},
		{"SERVER_IDLE_TIMEOUT_SECONDS", &config.ServerIdleTimeout, DefaultServerIdleTimeout},
		{"SERVER_SHUTDOWN_TIMEOUT_SECONDS", &config.ServerShutdownTimeout, DefaultServerShutdownTimeout},
	} {
		if *timeout.value <= 0 {
			*timeout.value = timeout.fallback
		}
		if *timeout.value > maxDurationSeconds {
			return fmt.Errorf("%s (%d) is too large for a duration", timeout.key, *timeout.value)
		}
	}
	return nil
}

func positiveConfigInt(key string, fallback int) (int, error) {
	raw := viper.GetString(key)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return value, nil
}

func applyDatabaseURL(config *Config) error {
	if config.DatabaseURL == "" {
		return nil
	}

	databaseURL, err := url.Parse(config.DatabaseURL)
	if err != nil || (databaseURL.Scheme != "postgres" && databaseURL.Scheme != "postgresql") || databaseURL.Hostname() == "" || databaseURL.Path == "" {
		return fmt.Errorf("DATABASE_URL must be a valid PostgreSQL URL")
	}
	if config.DBHost == "" {
		config.DBHost = databaseURL.Hostname()
	}
	if config.DBPort == "" {
		config.DBPort = databaseURL.Port()
		if config.DBPort == "" {
			config.DBPort = "5432"
		}
	}
	if config.DBUser == "" && databaseURL.User != nil {
		config.DBUser = databaseURL.User.Username()
	}
	if config.DBPassword == "" && databaseURL.User != nil {
		config.DBPassword, _ = databaseURL.User.Password()
	}
	if config.DBName == "" {
		config.DBName = strings.TrimPrefix(databaseURL.Path, "/")
	}
	if config.DBSSLMode == "" {
		config.DBSSLMode = databaseURL.Query().Get("sslmode")
	}
	if config.DBChannelBinding == "" {
		config.DBChannelBinding = databaseURL.Query().Get("channel_binding")
	}
	if _, err := strconv.Atoi(config.DBPort); err != nil {
		return fmt.Errorf("DATABASE_URL port must be numeric")
	}
	return nil
}

func validateChannelBinding(value string) error {
	switch value {
	case "disable", "prefer", "require":
		return nil
	default:
		return fmt.Errorf("DB_CHANNEL_BINDING must be one of disable, prefer, or require")
	}
}
