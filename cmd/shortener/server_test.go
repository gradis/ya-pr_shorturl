package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gradis/ya-pr_shorturl/internal/config"
)

func TestServerShutdown(t *testing.T) {
	for _, tc := range []struct {
		name          string
		secure, force bool
	}{{"http", false, false}, {"https", true, false}, {"timeout", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			started, draining, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				select {
				case <-release:
					_, _ = io.WriteString(w, "finished")
				case <-r.Context().Done():
				}
			})}
			server.RegisterOnShutdown(func() { close(draining) })
			client := &http.Client{Timeout: 5 * time.Second}
			scheme := "http"
			if tc.secure {
				scheme = "https"
				server.TLSConfig, err = serverTLS("", "")
				if err != nil {
					t.Fatal(err)
				}
				cert, err := x509.ParseCertificate(server.TLSConfig.Certificates[0].Certificate[0])
				if err != nil {
					t.Fatal(err)
				}
				roots := x509.NewCertPool()
				roots.AddCert(cert)
				client.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			timeout := 2 * time.Second
			if tc.force {
				timeout = 50 * time.Millisecond
			}
			done := make(chan error, 1)
			go func() { done <- runServer(ctx, cancel, server, ln, timeout) }()
			result := make(chan error, 1)
			go func() {
				resp, err := client.Get(scheme + "://" + ln.Addr().String())
				if err != nil {
					result <- err
					return
				}
				body, err := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if err == nil && (string(body) != "finished" || resp.StatusCode != 200) {
					err = fmt.Errorf("response %d %q", resp.StatusCode, body)
				}
				result <- err
			}()
			select {
			case <-started:
			case err := <-result:
				t.Fatalf("request failed: %v", err)
			case <-time.After(6 * time.Second):
				t.Fatal("request did not start")
			}
			cancel()
			select {
			case <-draining:
			case <-time.After(time.Second):
				t.Fatal("shutdown did not start")
			}
			if tc.force {
				if err := <-done; !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("shutdown: %v", err)
				}
				if <-result == nil {
					t.Fatal("request was not interrupted")
				}
				return
			}
			select {
			case err := <-done:
				t.Fatalf("shutdown returned before request completed: %v", err)
			default:
			}
			close(release)
			if err := <-result; err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStorageSelection(t *testing.T) {
	for _, path := range []string{"", t.TempDir() + "/data.json"} {
		repo, err := createStorage(context.Background(), config.Config{FileStoragePath: path})
		if err != nil {
			t.Fatal(err)
		}
		repo.Close()
	}
}
