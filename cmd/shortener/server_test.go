package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gradis/ya-pr_shorturl/internal/config"
)

func TestServerShutdown(t *testing.T) {
	for _, secure := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		server := &http.Server{Addr: "127.0.0.1:0", Handler: http.NewServeMux()}
		server.RegisterOnShutdown(func() { close(started) })
		cancel()
		if err := runServer(ctx, server, secure); err != nil {
			t.Fatal(err)
		}
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("Shutdown was not called")
		}
	}
	if err := runServer(context.Background(), &http.Server{Addr: "bad address"}, false); err == nil {
		t.Fatal("missing listen error")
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
