package config

import (
	"flag"
	"os"
	"testing"
)

func TestParseIgnoresDatabaseConnString(t *testing.T) {
	testEnv(t)
	t.Setenv("DATABASE_CONN_STRING", "postgres://app:root@localhost:5432/shortener?sslmode=disable")
	t.Setenv("FILE_STORAGE_PATH", "/tmp/storage.json")

	cfg, err := parse(flag.NewFlagSet("test", flag.ContinueOnError), nil)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.DatabaseDSN != "" {
		t.Fatalf("expected empty DatabaseDSN, got %q", cfg.DatabaseDSN)
	}

	if cfg.FileStoragePath != "/tmp/storage.json" {
		t.Fatalf("expected file storage path, got %q", cfg.FileStoragePath)
	}
}

func TestAuditConfig(t *testing.T) {
	testEnv(t)
	for _, tc := range []struct {
		name                               string
		args                               []string
		fileEnv, urlEnv, wantFile, wantURL string
	}{
		{name: "disabled"},
		{name: "flags", args: []string{"--audit-file=events.jsonl", "--audit-url=https://example.com/audit"}, wantFile: "events.jsonl", wantURL: "https://example.com/audit"},
		{name: "flags override environment", args: []string{"--audit-file=flag.jsonl", "--audit-url=https://flag.example"}, fileEnv: "env.jsonl", urlEnv: "https://env.example", wantFile: "flag.jsonl", wantURL: "https://flag.example"},
		{name: "explicit empty flag", args: []string{"-audit-file="}, fileEnv: "env.jsonl", urlEnv: "https://env.example", wantURL: "https://env.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {

			t.Setenv("AUDIT_FILE", tc.fileEnv)
			t.Setenv("AUDIT_URL", tc.urlEnv)
			cfg, err := parse(flag.NewFlagSet("test", flag.ContinueOnError), tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.AuditFile != tc.wantFile || cfg.AuditURL != tc.wantURL {
				t.Fatalf("audit config: %q %q", cfg.AuditFile, cfg.AuditURL)
			}
		})
	}
}

func TestHTTPS(t *testing.T) {
	testEnv(t)
	for _, tc := range []struct {
		env  string
		args []string
		want bool
	}{
		{"", nil, false}, {"", []string{"-s"}, true}, {"true", nil, true}, {"false", []string{"-s"}, true},
	} {
		t.Run(tc.env, func(t *testing.T) {

			if tc.env != "" {
				t.Setenv("ENABLE_HTTPS", tc.env)
			}
			cfg, err := parse(flag.NewFlagSet("test", flag.ContinueOnError), tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.EnableHTTPS; got != tc.want {
				t.Fatalf("HTTPS = %v", got)
			}
		})
	}
}

func TestConfigFile(t *testing.T) {
	testEnv(t)

	path := t.TempDir() + "/config.json"
	write := func(src string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	load := func(args ...string) (*Config, error) {
		return parse(flag.NewFlagSet("config", flag.ContinueOnError), args)
	}
	if _, err := load("-c", path); err == nil {
		t.Fatal("missing file")
	}
	write("{")
	if _, err := load("-config", path); err == nil {
		t.Fatal("invalid JSON")
	}
	write(`{"server_address":":8085","base_url":"https://host","file_storage_path":"file","database_dsn":"db","enable_https":true}`)
	cfg, err := load("-config", path)
	if err != nil || cfg.ServerAddress != ":8085" || cfg.BaseURL != "https://host" || cfg.FileStoragePath != "file" || cfg.DatabaseDSN != "db" || !cfg.EnableHTTPS {
		t.Fatalf("file: %+v %v", cfg, err)
	}
	t.Setenv("CONFIG", path)
	t.Setenv("BASE_URL", "http://env")
	if _, err := load("-c", "missing"); err == nil {
		t.Fatal("explicit configuration path ignored")
	}
	cfg, err = load()
	if err != nil || cfg.BaseURL != "http://env" {
		t.Fatalf("environment: %+v %v", cfg, err)
	}
	cfg, err = load("-c", path, "-s=false", "-f=", "-b", "http://flag", "-a", ":9090")
	if err != nil || cfg.EnableHTTPS || cfg.FileStoragePath != "" || cfg.ServerAddress != ":9090" || cfg.BaseURL != "http://flag" {
		t.Fatalf("override: %+v %v", cfg, err)
	}
	t.Setenv("ENABLE_HTTPS", "invalid")
	if _, err := load(); err == nil {
		t.Fatal("invalid bool")
	}
}

func testEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"TRUSTED_SUBNET", "CONFIG", "SERVER_ADDRESS", "BASE_URL", "DATABASE_DSN", "ENABLE_HTTPS", "FILE_STORAGE_PATH", "AUDIT_URL", "AUDIT_FILE", "TLS_CERT_FILE", "TLS_KEY_FILE"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("AUTH_SECRET", "test")
}

func TestValidation(t *testing.T) {
	testEnv(t)
	path := t.TempDir() + "/config.json"
	load := func(args ...string) (*Config, error) {
		return parse(flag.NewFlagSet("test", flag.ContinueOnError), args)
	}
	if err := os.Unsetenv("AUTH_SECRET"); err != nil {
		t.Fatal(err)
	}
	if _, err := load(); err == nil {
		t.Fatal("missing secret accepted")
	}
	t.Setenv("CONFIG", path)
	for _, src := range []string{"null", "{}", `{"auth_secret":" "}`, `{"auth_secret":"key","enable_https":null}`, `{"auth_secret":"key","enable_htps":true}`, `{"auth_secret":"key"} {}`, `{"auth_secret":"key","tls_cert_file":"cert"}`} {
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := load(); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
	if err := os.WriteFile(path, []byte(`{"auth_secret":"key","file_storage_path":"file","tls_cert_file":"cert","tls_key_file":"key"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("TLS_CERT_FILE", "env")
	cfg, err := load("-s", "-tls-key=flag")
	if err != nil || cfg.FileStoragePath != "" || cfg.BaseURL != "https://localhost:8080" || cfg.TLSCertFile != "env" || cfg.TLSKeyFile != "flag" {
		t.Fatalf("invalid settings: %v", err)
	}
}

func TestTrustedSubnet(t *testing.T) {
	testEnv(t)
	path := t.TempDir() + "/config.json"
	if err := os.WriteFile(path, []byte(`{"trusted_subnet":"10.0.0.0/8"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG", path)
	for _, tc := range []struct {
		env  string
		args []string
		want string
	}{{"unset", nil, "10.0.0.0/8"}, {"", nil, ""}, {"127.0.0.1/32", nil, "127.0.0.1/32"}, {"", []string{"-t", "::1/128"}, "::1/128"}, {"127.0.0.1/32", []string{"-t", "::1/128"}, "::1/128"}} {
		if tc.env != "unset" {
			t.Setenv("TRUSTED_SUBNET", tc.env)
		}
		cfg, err := parse(flag.NewFlagSet("test", flag.ContinueOnError), tc.args)
		if err != nil || cfg.TrustedSubnet != tc.want {
			t.Fatalf("expected %s, got %+v %v", tc.want, cfg, err)
		}
	}
}
