package config

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

// Config содержит настройки HTTP-сервера, хранилища, аутентификации и аудита.
type Config struct {
	// TrustedSubnet задаёт разрешённую подсеть для статистики.
	TrustedSubnet string `json:"trusted_subnet"`
	// ServerAddress — адрес прослушивания HTTP-сервера.
	ServerAddress string `json:"server_address"`
	// BaseURL — базовый URL для формирования коротких ссылок.
	BaseURL string `json:"base_url"`
	// FileStoragePath — путь к файлу хранения ссылок; пустой путь отключает файловое хранение.
	FileStoragePath string `json:"file_storage_path"`
	// DatabaseDSN — DSN PostgreSQL; при заданном значении БД имеет приоритет над файлом.
	DatabaseDSN string `json:"database_dsn"`
	// AuditFile — путь к JSON Lines файлу аудита; пустое значение отключает приёмник.
	AuditFile string `json:"audit_file"`
	// AuditURL — абсолютный HTTP(S) URL приёмника аудита; пустое значение отключает приёмник.
	AuditURL string `json:"audit_url"`
	// AuthSecret — ключ HMAC для подписи и проверки cookie пользователя.
	AuthSecret string `json:"auth_secret"`
	// EnableHTTPS включает TLS.
	EnableHTTPS bool `json:"enable_https"`
}

// Parse читает конфигурацию приложения при запуске.
func Parse() *Config {
	cfg, err := parse(flag.CommandLine, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	return cfg
}

func parse(fs *flag.FlagSet, args []string) (*Config, error) {
	cfg := Config{ServerAddress: "localhost:8080", BaseURL: "http://localhost:8080", AuthSecret: "shortener-auth-secret"}
	var file string
	fs.StringVar(&file, "c", "", "configuration file")
	fs.StringVar(&file, "config", "", "configuration file")
	fs.StringVar(&cfg.ServerAddress, "a", cfg.ServerAddress, "server address")
	fs.StringVar(&cfg.BaseURL, "b", cfg.BaseURL, "base URL")
	fs.StringVar(&cfg.FileStoragePath, "f", "", "file storage path")
	fs.StringVar(&cfg.DatabaseDSN, "d", "", "database DSN")
	fs.StringVar(&cfg.AuthSecret, "auth-secret", cfg.AuthSecret, "authentication cookie signing secret")
	fs.StringVar(&cfg.AuditFile, "audit-file", "", "audit log file path")
	fs.StringVar(&cfg.AuditURL, "audit-url", "", "audit receiver URL")
	fs.StringVar(&cfg.TrustedSubnet, "t", "", "trusted subnet CIDR")
	fs.BoolVar(&cfg.EnableHTTPS, "s", false, "enable HTTPS")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	values := map[string]string{}
	fs.Visit(func(f *flag.Flag) { values[f.Name] = f.Value.String() })
	_, short := values["c"]
	_, long := values["config"]
	if env, ok := lookupNonEmptyEnv("CONFIG"); ok && !short && !long {
		file = env
	}
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}

	}
	for k, target := range map[string]*string{
		"SERVER_ADDRESS": &cfg.ServerAddress, "BASE_URL": &cfg.BaseURL,
		"FILE_STORAGE_PATH": &cfg.FileStoragePath, "DATABASE_DSN": &cfg.DatabaseDSN,
		"TRUSTED_SUBNET": &cfg.TrustedSubnet,
		"AUTH_SECRET":    &cfg.AuthSecret, "AUDIT_FILE": &cfg.AuditFile, "AUDIT_URL": &cfg.AuditURL,
	} {
		if value, ok := lookupNonEmptyEnv(k); ok {
			*target = value
		}
	}
	_, httpsFlag := values["s"]
	if value, ok := lookupNonEmptyEnv("ENABLE_HTTPS"); ok && !httpsFlag {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return nil, fmt.Errorf("ENABLE_HTTPS: %w", err)
		}
		cfg.EnableHTTPS = enabled
	}
	// Explicit flags take precedence over environment and JSON, including false and empty strings.
	for k, v := range values {
		if err := fs.Set(k, v); err != nil {
			return nil, err
		}
	}
	return &cfg, nil
}

func lookupNonEmptyEnv(key string) (string, bool) {
	value, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(value) == "" {
		return "", false
	}

	return value, true
}
