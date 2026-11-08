// gateway_close_test.go checks that Gateway.Close stops the upload scan workers before it
// returns: a scan in progress is cancelled, Close waits for it, and nothing is recorded for
// the file afterwards (it stays pending and is scanned again at the next start). Without
// this, a worker could write into the data directory after shutdown (seen as a flaky
// "directory not empty" when a test's temp dir was removed).
package gateway

import (
	"context"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/uploads"
)

// slowScanner blocks until its context ends, then takes a while to return.
type slowScanner struct {
	started  chan struct{}
	finished atomic.Bool
}

func (s *slowScanner) Scan(ctx context.Context, r io.Reader) (uploads.Verdict, string, error) {
	close(s.started)
	<-ctx.Done()
	time.Sleep(200 * time.Millisecond)
	s.finished.Store(true)
	return "", "", ctx.Err()
}

func TestCloseWaitsForScanWorkers(t *testing.T) {
	e, key := uploadTestEnv(t, func(c *Config) { c.ScanClamdAddr = "tcp:127.0.0.1:1" })
	sc := &slowScanner{started: make(chan struct{})}
	e.gw.uploads.scanner = sc // before the upload: the queue send orders it before the worker's read
	id := simpleUpload(t, e, key, "a.txt", []byte("hi\n"))
	select {
	case <-sc.started:
	case <-time.After(5 * time.Second):
		t.Fatal("scan did not start")
	}
	began := time.Now()
	e.gw.Close()
	if !sc.finished.Load() {
		t.Fatal("Close returned while a scan was still running")
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Fatalf("Close took %v", d)
	}
	rec, err := e.gw.AttachmentStore.Get(e.gw.Keys.Authenticate(key).ID, id)
	if err != nil || rec.ScanStatus != ScanPending {
		t.Fatalf("after Close: %+v %v", rec, err)
	}
}
