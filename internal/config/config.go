package config

import (
	"flag"
	"log"
	"os"
	"strconv"
	"strings"
)

// Config содержит настройки HTTP-сервера, хранилища, аутентификации и аудита.
type Config struct {
	// ServerAddress — адрес прослушивания HTTP-сервера.
	ServerAddress string
	// BaseURL — базовый URL для формирования коротких ссылок.
	BaseURL string
	// FileStoragePath — путь к файлу хранения ссылок; пустой путь отключает файловое хранение.
	FileStoragePath string
	// DatabaseDSN — DSN PostgreSQL; при заданном значении БД имеет приоритет над файлом.
	DatabaseDSN string
	// AuditFile — путь к JSON Lines файлу аудита; пустое значение отключает приёмник.
	AuditFile string
	// AuditURL — абсолютный HTTP(S) URL приёмника аудита; пустое значение отключает приёмник.
	AuditURL string
	// AuthSecret — ключ HMAC для подписи и проверки cookie пользователя.
	AuthSecret string
	// EnableHTTPS включает TLS.
	EnableHTTPS bool
}

// Parse регистрирует флаги в flag.CommandLine и читает аргументы процесса.
// Явные флаги имеют приоритет над непустыми переменными окружения.
// Предназначена для однократного вызова при запуске приложения.
func Parse() *Config {
	cfg := &Config{
		ServerAddress:   "localhost:8080",
		BaseURL:         "http://localhost:8080",
		FileStoragePath: "",
		DatabaseDSN:     "",
		AuthSecret:      "shortener-auth-secret",
	}

	flag.StringVar(
		&cfg.ServerAddress,
		"a",
		cfg.ServerAddress,
		"server address",
	)

	flag.StringVar(
		&cfg.BaseURL,
		"b",
		cfg.BaseURL,
		"base URL",
	)

	flag.StringVar(
		&cfg.FileStoragePath,
		"f",
		cfg.FileStoragePath,
		"file storage path",
	)

	flag.StringVar(
		&cfg.DatabaseDSN,
		"d",
		cfg.DatabaseDSN,
		"database DSN",
	)

	flag.StringVar(
		&cfg.AuthSecret,
		"auth-secret",
		cfg.AuthSecret,
		"authentication cookie signing secret",
	)

	flag.StringVar(&cfg.AuditFile, "audit-file", "", "audit log file path")
	flag.StringVar(&cfg.AuditURL, "audit-url", "", "audit receiver URL")

	flag.BoolVar(&cfg.EnableHTTPS, "s", false, "enable HTTPS")
	flag.Parse()
	explicit := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	if value, ok := lookupNonEmptyEnv("ENABLE_HTTPS"); ok && !explicit["s"] {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			log.Fatal("invalid ENABLE_HTTPS")
		}
		cfg.EnableHTTPS = enabled
	}

	applyEnv := func(name, key string, target *string) {
		if explicit[name] {
			return
		}
		if value, ok := lookupNonEmptyEnv(key); ok {
			*target = value
		}
	}
	applyEnv("a", "SERVER_ADDRESS", &cfg.ServerAddress)
	applyEnv("b", "BASE_URL", &cfg.BaseURL)
	applyEnv("f", "FILE_STORAGE_PATH", &cfg.FileStoragePath)
	applyEnv("d", "DATABASE_DSN", &cfg.DatabaseDSN)
	applyEnv("auth-secret", "AUTH_SECRET", &cfg.AuthSecret)
	applyEnv("audit-file", "AUDIT_FILE", &cfg.AuditFile)
	applyEnv("audit-url", "AUDIT_URL", &cfg.AuditURL)
	return cfg
}

func lookupNonEmptyEnv(key string) (string, bool) {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return "", false
	}

	return value, true
}
