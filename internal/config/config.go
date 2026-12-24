package config

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Config содержит настройки HTTP-сервера, хранилища, аутентификации и аудита.
type Config struct {
	// TrustedProxy задаёт CIDR непосредственного прокси для статистики.
	TrustedProxy string `json:"trusted_proxy"`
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
	// TLSCertFile и TLSKeyFile указывают на пару PEM-файлов.
	TLSCertFile string `json:"tls_cert_file"`
	TLSKeyFile  string `json:"tls_key_file"`
}

// Parse читает настройки и возвращает ошибку до запуска сервера.
func Parse() (*Config, error) {
	return parse(flag.NewFlagSet("shortener", flag.ContinueOnError), os.Args[1:])
}

func parse(fs *flag.FlagSet, args []string) (*Config, error) {
	var cfg Config
	cfg.ServerAddress = "localhost:8080"
	var file string
	fs.StringVar(&file, "c", "", "configuration file")
	fs.StringVar(&file, "config", "", "configuration file")
	options := []struct {
		name, env, usage string
		target           *string
	}{
		{"a", "SERVER_ADDRESS", "server address", &cfg.ServerAddress},
		{"b", "BASE_URL", "base URL", &cfg.BaseURL},
		{"f", "FILE_STORAGE_PATH", "file storage path", &cfg.FileStoragePath},
		{"d", "DATABASE_DSN", "database DSN", &cfg.DatabaseDSN},
		{"auth-secret", "AUTH_SECRET", "cookie signing secret", &cfg.AuthSecret},
		{"audit-file", "AUDIT_FILE", "audit log file", &cfg.AuditFile},
		{"trusted-proxy", "TRUSTED_PROXY", "trusted reverse proxy CIDR", &cfg.TrustedProxy},
		{"t", "TRUSTED_SUBNET", "trusted subnet CIDR", &cfg.TrustedSubnet},
		{"audit-url", "AUDIT_URL", "audit receiver URL", &cfg.AuditURL},
		{"tls-cert", "TLS_CERT_FILE", "TLS certificate PEM", &cfg.TLSCertFile},
		{"tls-key", "TLS_KEY_FILE", "TLS private key PEM", &cfg.TLSKeyFile},
	}
	for _, opt := range options {
		fs.String(opt.name, *opt.target, opt.usage)
	}
	https := fs.Bool("s", false, "enable HTTPS")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	explicit := map[string]string{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = f.Value.String() })
	_, short := explicit["c"]
	_, long := explicit["config"]
	if !short && !long {
		file = os.Getenv("CONFIG")
	}
	if file != "" {
		if err := readJSON(file, &cfg); err != nil {
			return nil, fmt.Errorf("config %s: %w", file, err)
		}
	}
	for _, opt := range options {
		if value, ok := explicit[opt.name]; ok {
			*opt.target = value
		} else if value, ok := os.LookupEnv(opt.env); ok {
			*opt.target = value
		}
	}
	if _, ok := explicit["s"]; ok {
		cfg.EnableHTTPS = *https
	} else if value, ok := os.LookupEnv("ENABLE_HTTPS"); ok {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return nil, fmt.Errorf("ENABLE_HTTPS: %w", err)
		}
		cfg.EnableHTTPS = enabled
	}
	if strings.TrimSpace(cfg.AuthSecret) == "" {
		return nil, fmt.Errorf("AUTH_SECRET, -auth-secret or auth_secret must be non-empty")
	}
	if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
		return nil, fmt.Errorf("tls_cert_file and tls_key_file must be set together")
	}
	if cfg.BaseURL == "" {
		scheme := "http"
		if cfg.EnableHTTPS {
			scheme = "https"
		}
		cfg.BaseURL = scheme + "://localhost:8080"
	}
	return &cfg, nil
}

func readJSON(path string, cfg *Config) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(cfg); err != nil {
		return err
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return fmt.Errorf("expected a single JSON object")
	}
	// Decoding null into a scalar silently retains its previous value.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return fmt.Errorf("expected a JSON object")
	}
	for name, value := range fields {
		if string(value) == "null" {
			return fmt.Errorf("%s cannot be null", name)
		}
	}
	return nil
}
