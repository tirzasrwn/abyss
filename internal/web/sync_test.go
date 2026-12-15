package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"abyss/internal/config"
	"abyss/internal/gitx"
)

func startServer(t *testing.T, syncFn func(context.Context) error, interval time.Duration) (*Server, context.CancelFunc) {
	t.Helper()
	s := New(config.Config{Addr: "127.0.0.1:0"}, &fakeNotes{}, nil, syncFn)
	s.Interval = interval
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = s.Run(ctx) }()
	return s, cancel
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met within 1s")
}

func TestTouchSchedulesSync(t *testing.T) {
	var n atomic.Int32
	s, cancel := startServer(t, func(context.Context) error {
		n.Add(1)
		return nil
	}, 20*time.Millisecond)
	defer cancel()

	s.Touch()
	waitFor(t, func() bool { return n.Load() == 1 })

	// A successful sync must not re-arm on its own: still one call.
	time.Sleep(80 * time.Millisecond)
	if got := n.Load(); got != 1 {
		t.Fatalf("sync ran %d times after one Touch, want 1", got)
	}
}

func TestFailedSyncRetriesWhileServeAlive(t *testing.T) {
	var n atomic.Int32
	s, cancel := startServer(t, func(context.Context) error {
		n.Add(1)
		return context.DeadlineExceeded
	}, 20*time.Millisecond)
	defer cancel()

	s.Touch()
	waitFor(t, func() bool { return n.Load() >= 2 })

	// The header surfaces the failed state and the last error.
	rec := do(t, s.Handler(), http.MethodGet, "/", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(strings.ToLower(body), "failed") {
		t.Errorf("header missing failed state:\n%s", body)
	}
}

func TestNoSyncWithoutTouch(t *testing.T) {
	var n atomic.Int32
	_, cancel := startServer(t, func(context.Context) error {
		n.Add(1)
		return nil
	}, 20*time.Millisecond)
	defer cancel()

	time.Sleep(150 * time.Millisecond)
	if got := n.Load(); got != 0 {
		t.Fatalf("sync ran %d times without Touch, want 0", got)
	}
}

func TestManualSyncRouteRunsSyncFn(t *testing.T) {
	var n atomic.Int32
	s, cancel := startServer(t, func(context.Context) error {
		n.Add(1)
		return nil
	}, time.Hour)
	defer cancel()

	rec := postForm(t, s.Handler(), "/sync", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d, want 303: %s", rec.Code, rec.Body.String())
	}
	if got := n.Load(); got != 1 {
		t.Fatalf("manual sync ran %d times, want 1", got)
	}
}

func TestDirtyTreeStopsAutoRetry(t *testing.T) {
	var n atomic.Int32
	s, cancel := startServer(t, func(context.Context) error {
		n.Add(1)
		return fmt.Errorf("sync: %w", gitx.ErrDirty)
	}, 10*time.Millisecond)
	defer cancel()

	s.Touch()
	waitFor(t, func() bool { return n.Load() == 1 })

	// A dirty tree cannot fix itself: no retry until the next write.
	time.Sleep(120 * time.Millisecond)
	if got := n.Load(); got != 1 {
		t.Fatalf("dirty sync ran %d times, want 1 with no further Touch", got)
	}

	s.Touch()
	waitFor(t, func() bool { return n.Load() == 2 })
}

func TestSyncRunsSingleFlight(t *testing.T) {
	var active, peak atomic.Int32
	s := New(config.Config{Addr: "127.0.0.1:0"}, &fakeNotes{}, nil, func(context.Context) error {
		cur := active.Add(1)
		for {
			old := peak.Load()
			if cur <= old || peak.CompareAndSwap(old, cur) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		active.Add(-1)
		return nil
	})

	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.runSync(context.Background())
		}()
	}
	wg.Wait()

	if got := peak.Load(); got != 1 {
		t.Fatalf("peak concurrent syncs %d, want 1", got)
	}
}

func TestSyncRedirectsToNext(t *testing.T) {
	s := newTestServer()
	rec := postForm(t, s.Handler(), "/sync", map[string]string{"next": "/n/human/2026/12/x.md"})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/n/human/2026/12/x.md" {
		t.Fatalf("status=%d location=%q", rec.Code, rec.Header().Get("Location"))
	}
	rec = postForm(t, s.Handler(), "/sync", map[string]string{"next": "//evil.example"})
	if rec.Header().Get("Location") != "/" {
		t.Fatalf("unsafe next location=%q", rec.Header().Get("Location"))
	}
}
