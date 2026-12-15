package config

import (
	"flag"
	"os"
	"testing"
)

func TestParseIgnoresDatabaseConnString(t *testing.T) {
	t.Setenv("DATABASE_CONN_STRING", "postgres://app:root@localhost:5432/shortener?sslmode=disable")
	t.Setenv("FILE_STORAGE_PATH", "/tmp/storage.json")

	cfg := Parse()

	if cfg.DatabaseDSN != "" {
		t.Fatalf("expected empty DatabaseDSN, got %q", cfg.DatabaseDSN)
	}

	if cfg.FileStoragePath != "/tmp/storage.json" {
		t.Fatalf("expected file storage path, got %q", cfg.FileStoragePath)
	}
}

func TestAuditConfig(t *testing.T) {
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
			oldFlags, oldArgs := flag.CommandLine, os.Args
			t.Cleanup(func() { flag.CommandLine = oldFlags; os.Args = oldArgs })
			flag.CommandLine = flag.NewFlagSet("test", flag.ContinueOnError)
			os.Args = append([]string{"test"}, tc.args...)
			t.Setenv("AUDIT_FILE", tc.fileEnv)
			t.Setenv("AUDIT_URL", tc.urlEnv)
			cfg := Parse()
			if cfg.AuditFile != tc.wantFile || cfg.AuditURL != tc.wantURL {
				t.Fatalf("audit config: %q %q", cfg.AuditFile, cfg.AuditURL)
			}
		})
	}
}

func TestHTTPS(t *testing.T) {
	for _, tc := range []struct {
		env  string
		args []string
		want bool
	}{
		{"", nil, false}, {"", []string{"-s"}, true}, {"true", nil, true}, {"false", []string{"-s"}, true},
	} {
		t.Run(tc.env, func(t *testing.T) {
			old, args := flag.CommandLine, os.Args
			t.Cleanup(func() { flag.CommandLine, os.Args = old, args })
			flag.CommandLine = flag.NewFlagSet("test", flag.ContinueOnError)
			os.Args = append([]string{"test"}, tc.args...)
			t.Setenv("ENABLE_HTTPS", tc.env)
			if got := Parse().EnableHTTPS; got != tc.want {
				t.Fatalf("HTTPS = %v", got)
			}
		})
	}
}

func TestConfigFile(t *testing.T) {
	for _, key := range []string{"CONFIG", "SERVER_ADDRESS", "BASE_URL", "DATABASE_DSN", "ENABLE_HTTPS", "FILE_STORAGE_PATH"} {
		t.Setenv(key, "")
	}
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

func TestTrustedSubnet(t *testing.T) {
	path := t.TempDir() + "/config.json"
	if err := os.WriteFile(path, []byte(`{"trusted_subnet":"10.0.0.0/8"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG", path)
	for _, tc := range []struct {
		env  string
		args []string
		want string
	}{{"", nil, "10.0.0.0/8"}, {"", []string{"-t", "::1/128"}, "::1/128"}, {"127.0.0.1/32", []string{"-t", "::1/128"}, "127.0.0.1/32"}} {
		t.Setenv("TRUSTED_SUBNET", tc.env)
		cfg, err := parse(flag.NewFlagSet("test", flag.ContinueOnError), tc.args)
		if err != nil || cfg.TrustedSubnet != tc.want {
			t.Fatalf("expected %s, got %+v %v", tc.want, cfg, err)
		}
	}
}
