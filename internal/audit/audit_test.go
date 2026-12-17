package audit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type observerFunc func(context.Context, Event) error

func (f observerFunc) Update(ctx context.Context, e Event) error { return f(ctx, e) }

func TestPublisherContinuesAfterFailure(t *testing.T) {
	want := Event{TS: 123, Action: "shorten", URL: "https://example.com", UserID: "user"}
	called := false
	p := NewPublisher(nil, observerFunc(func(context.Context, Event) error { return errors.New("failed") }), observerFunc(func(_ context.Context, e Event) error {
		called = true
		if e != want {
			t.Errorf("event = %+v", e)
		}
		return nil
	}))
	p.Notify(context.Background(), want)
	p.Close()
	if !called {
		t.Fatal("second observer was not notified")
	}
	NewPublisher(nil).Notify(context.Background(), want)
}

func TestFileObserverAppendConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	original := Event{TS: 1, Action: "follow", URL: "https://example.com"}
	data, _ := json.Marshal(original)
	if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	observer, err := NewFileObserver(path)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := observer.Update(context.Background(), original); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := observer.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	decoder := json.NewDecoder(f)
	for i := 0; i < 31; i++ {
		var e Event
		if err := decoder.Decode(&e); err != nil {
			t.Fatal(err)
		}
		if e != original {
			t.Fatalf("event = %+v", e)
		}
	}
}

func TestHTTPObserver(t *testing.T) {
	want := Event{TS: 123, Action: "follow", URL: "https://example.com", UserID: "u"}
	for _, status := range []int{http.StatusNoContent, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
					t.Error("invalid HTTP request")
				}
				var got Event
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Error(err)
				}
				if got != want {
					t.Errorf("event = %+v", got)
				}
				w.WriteHeader(status)
			}))
			defer server.Close()
			observer, err := NewHTTPObserver(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			err = observer.Update(context.Background(), want)
			if (err != nil) != (status >= 300) {
				t.Fatalf("unexpected delivery error: %v", err)
			}
		})
	}
	for _, endpoint := range []string{"relative", "ftp://example.com", "http://"} {
		if _, err := NewHTTPObserver(endpoint); err == nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
}

func TestPublisherIsolatesSlowObserver(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	fast := make(chan int64, 1)
	var received int
	p := NewPublisher(nil, observerFunc(func(context.Context, Event) error {
		if received == 0 {
			close(started)
		}
		<-release
		received++
		return nil
	}), observerFunc(func(ctx context.Context, e Event) error {
		if ctx.Err() != nil {
			t.Error(ctx.Err())
		}
		fast <- e.TS
		return nil
	}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range queueSize + 2 {
			p.Notify(ctx, Event{TS: int64(i)})
			if i == 0 {
				<-started
			}
			if <-fast != int64(i) {
				t.Error("wrong delivery order")
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("slow observer blocked delivery")
	}
	close(release)
	p.Close()
	if received != queueSize+1 {
		t.Fatalf("slow observer received %d events", received)
	}
}

func TestHTTPRetryPolicy(t *testing.T) {
	for _, tc := range []struct{ status, attempts int }{{503, 3}, {400, 1}} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) < 3 {
					w.WriteHeader(tc.status)
				}
			}))
			defer server.Close()
			o, err := NewHTTPObserver(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			err = o.Update(context.Background(), Event{})
			if (err != nil) != (tc.status == 400) || int(calls.Load()) != tc.attempts {
				t.Fatalf("attempts=%d err=%v", calls.Load(), err)
			}
		})
	}
}
