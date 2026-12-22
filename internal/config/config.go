package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var validSchemaRe = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

type Config struct {
	Port      string
	AppURL    string
	LogLevel  string
	LogFormat string

	AdminToken          string
	InternalAdminSecret string
	EncryptionKey       string

	DatabaseURL   string
	DirectURL     string
	DBSchema      string
	DBMaxOpen     int
	DBMaxIdle     int
	DBAutoMigrate bool

	UpstashRedisURL string
	RedisKeyPrefix  string

	Services map[string]string // auth, payment, notification, file, chatbot, search -> base URL
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:                getEnv("PORT", "8090"),
		AppURL:              strings.TrimRight(getEnv("APP_URL", "http://localhost:8090"), "/"),
		LogLevel:            getEnv("LOG_LEVEL", "info"),
		LogFormat:           getEnv("LOG_FORMAT", "json"),
		AdminToken:          strings.TrimSpace(os.Getenv("ADMIN_TOKEN")),
		InternalAdminSecret: strings.TrimSpace(os.Getenv("INTERNAL_ADMIN_SECRET")),
		EncryptionKey:       strings.TrimSpace(os.Getenv("ENCRYPTION_KEY")),
		DatabaseURL:         strings.TrimSpace(os.Getenv("DATABASE_URL")),
		DirectURL:           strings.TrimSpace(os.Getenv("DIRECT_URL")),
		DBSchema:            getEnv("DB_SCHEMA", "svc_control_plane"),
		DBMaxOpen:           getEnvInt("DB_MAX_OPEN_CONNS", 15),
		DBMaxIdle:           getEnvInt("DB_MAX_IDLE_CONNS", 5),
		DBAutoMigrate:       getEnvBool("DB_AUTO_MIGRATE", true),
		UpstashRedisURL:     strings.TrimSpace(os.Getenv("UPSTASH_REDIS_URL")),
		RedisKeyPrefix:      getEnv("REDIS_KEY_PREFIX", "cp:"),
		Services: map[string]string{
			"auth":         strings.TrimRight(strings.TrimSpace(os.Getenv("SVC_AUTH_URL")), "/"),
			"payment":      strings.TrimRight(strings.TrimSpace(os.Getenv("SVC_PAYMENT_URL")), "/"),
			"notification": strings.TrimRight(strings.TrimSpace(os.Getenv("SVC_NOTIFICATION_URL")), "/"),
			"file":         strings.TrimRight(strings.TrimSpace(os.Getenv("SVC_FILE_URL")), "/"),
			"chatbot":      strings.TrimRight(strings.TrimSpace(os.Getenv("SVC_CHATBOT_URL")), "/"),
			"search":       strings.TrimRight(strings.TrimSpace(os.Getenv("SVC_SEARCH_URL")), "/"),
			"geo":          strings.TrimRight(strings.TrimSpace(os.Getenv("SVC_GEO_URL")), "/"),
		},
	}

	if !validSchemaRe.MatchString(cfg.DBSchema) {
		return nil, fmt.Errorf("invalid DB_SCHEMA %q", cfg.DBSchema)
	}
	if cfg.AdminToken == "" {
		return nil, fmt.Errorf("ADMIN_TOKEN must be set")
	}
	if cfg.InternalAdminSecret == "" {
		return nil, fmt.Errorf("INTERNAL_ADMIN_SECRET must be set")
	}
	if cfg.EncryptionKey == "" {
		return nil, fmt.Errorf("ENCRYPTION_KEY must be set (for AES-256-GCM at-rest encryption)")
	}
	return cfg, nil
}

func getEnv(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func getEnvInt(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func getEnvBool(k string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(k)))
	if v == "" {
		return def
	}
	return v == "true" || v == "1" || v == "yes"
}
