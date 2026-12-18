package pool_test

import (
	"sync"
	"testing"

	"github.com/gradis/ya-pr_shorturl/internal/pool"
)

type buffer struct {
	data   []byte
	resets *int
}

func (b *buffer) Reset() {
	b.data = b.data[:0]
	if b.resets != nil {
		*b.resets++
	}
}

func TestResetOnPut(t *testing.T) {
	var resets int
	p := pool.New(func() *buffer { return &buffer{resets: &resets} })
	b := p.Get()
	b.data = append(b.data, 1)
	p.Put(b)
	if resets != 1 {
		t.Fatalf("Reset calls = %d, want 1", resets)
	}
	if len(p.Get().data) != 0 {
		t.Fatal("dirty buffer")
	}
}

func TestConcurrentReuse(t *testing.T) {
	p := pool.New(func() *buffer { return &buffer{} })
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 100 {
				b := p.Get()
				if len(b.data) != 0 {
					t.Error("unexpected data")
					return
				}
				b.data = append(b.data, 42)
				p.Put(b)
			}
		})
	}
	wg.Wait()
}
