package offline

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestParallelDownload(t *testing.T) {
	data := make([]byte, parallelThreshold+3)
	for i := range data {
		data[i] = byte(i % 251)
	}
	var requests atomic.Int32
	ready := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=0-0" {
			if requests.Add(1) == 4 {
				close(ready)
			}
			select {
			case <-ready:
			case <-time.After(5 * time.Second):
				t.Error("segments did not overlap")
				w.WriteHeader(500)
				return
			}
		}
		http.ServeContent(w, r, "model", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	p := filepath.Join(t.TempDir(), "model")
	res := resource{URL: server.URL, Hash: fmt.Sprintf("%x", sha256.Sum256(data))}
	var done, speed int64
	if err := fetch(t.Context(), p, res, func(n, rate int64) { done, speed = n, rate }); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 4 || done != int64(len(data)) || speed <= 0 || !valid(p, res.Hash) {
		t.Fatal(requests.Load(), done, speed)
	}
	entries, err := os.ReadDir(filepath.Dir(p))
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}

func TestResumeAfterDisconnectAcrossMirrors(t *testing.T) {
	data := bytes.Repeat([]byte("abc"), 10000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		span := r.Header.Get("Range")
		if span != "bytes=0-0" {
			if r.URL.Path == "/first" {
				w.Header().Set("Content-Range", "bytes 0-29999/30000")
				w.Header().Set("Content-Length", "30000")
				w.WriteHeader(206)
				w.Write(data[:12345])
				return
			}
			if span != "bytes=12345-29999" {
				t.Errorf("resume range %q", span)
			}
		}
		http.ServeContent(w, r, "model", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	p := filepath.Join(t.TempDir(), "model")
	res := resource{URL: server.URL + "/first", Hash: fmt.Sprintf("%x", sha256.Sum256(data))}
	if err := fetch(t.Context(), p, res, nil); err == nil {
		t.Fatal("truncation accepted")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("partial file published")
	}
	res.URL = server.URL + "/second"
	var done int64
	if err := fetch(t.Context(), p, res, func(n, _ int64) { done = n }); err != nil {
		t.Fatal(err)
	}
	if done != int64(len(data)) || !valid(p, res.Hash) {
		t.Fatal(done)
	}
}

func TestInconsistentRangeFallback(t *testing.T) {
	data := []byte("complete")
	var full atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Range") {
		case "":
			full.Add(1)
			w.Write(data)
		case "bytes=0-0":
			http.ServeContent(w, r, "model", time.Time{}, bytes.NewReader(data))
		default:
			w.Header().Set("Content-Range", "bytes 0-0/8")
			w.WriteHeader(206)
			w.Write(data[:1])
		}
	}))
	defer server.Close()
	p := filepath.Join(t.TempDir(), "model")
	res := resource{URL: server.URL, Hash: fmt.Sprintf("%x", sha256.Sum256(data))}
	if err := fetch(t.Context(), p, res, nil); err != nil {
		t.Fatal(err)
	}
	if full.Load() != 1 || !valid(p, res.Hash) {
		t.Fatal("missing fallback")
	}
}

func TestCancelParallelAndResumeOnlyMissingBytes(t *testing.T) {
	data := make([]byte, parallelThreshold)
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	var resumed atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		span := r.Header.Get("Range")
		if r.URL.Path == "/retry" && span != "bytes=0-0" {
			resumed.Add(1)
			if span != "bytes=4096-2097151" {
				t.Errorf("unexpected range %q", span)
			}
		}
		if r.URL.Path == "/first" && span == "bytes=0-2097151" {
			w.Header().Set("Content-Range", "bytes 0-2097151/8388608")
			w.Header().Set("Content-Length", "2097152")
			w.WriteHeader(206)
			w.Write(data[:4096])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		http.ServeContent(w, r, "model", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	p := filepath.Join(t.TempDir(), "model")
	res := resource{URL: server.URL + "/first", Hash: fmt.Sprintf("%x", sha256.Sum256(data))}
	err := fetch(ctx, p, res, func(n, _ int64) {
		if n == (6<<20)+4096 {
			cancel()
		}
	})
	if err != context.Canceled {
		t.Fatalf("cancel: %v", err)
	}
	res.URL = server.URL + "/retry"
	if err := fetch(t.Context(), p, res, nil); err != nil {
		t.Fatal(err)
	}
	if resumed.Load() != 1 || !valid(p, res.Hash) {
		t.Fatal("resume failed")
	}
}

func TestMirrorSwitchResumesOnlyUnwrittenBytes(t *testing.T) {
	data := make([]byte, parallelThreshold)
	for i := range data {
		data[i] = byte(i % 251)
	}
	var interrupted, resumed, healthy atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		span := r.Header.Get("Range")
		switch r.URL.Path {
		case "/broken":
			interrupted.Add(1)
			w.Header().Set("Content-Range", "bytes 0-2097151/8388608")
			w.Header().Set("Content-Length", "2097152")
			w.WriteHeader(206)
			w.Write(data[:16384])
			return
		case "/slow":
			if span != "bytes=2097152-4194303" {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Range", "bytes 2097152-4194303/8388608")
			w.Header().Set("Content-Length", "2097152")
			w.WriteHeader(206)
			w.Write(data[2097152 : 2097152+4096])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		case "/fast":
			switch span {
			case "bytes=16384-2097151", "bytes=2101248-4194303":
				resumed.Add(1)
			case "bytes=4194304-6291455", "bytes=6291456-8388607":
				healthy.Add(1)
			default:
				t.Errorf("unexpected retry %s", span)
			}
			http.ServeContent(w, r, "model", time.Time{}, bytes.NewReader(data))
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	p := filepath.Join(t.TempDir(), "model")
	res := resource{URL: server.URL + "/broken", Hash: fmt.Sprintf("%x", sha256.Sum256(data)), Size: int64(len(data))}
	var done int64
	err := fetch(ctx, p, res, func(n, _ int64) { done = n }, server.URL+"/slow", server.URL+"/fast", server.URL+"/fast")
	if err != nil || done != res.Size || interrupted.Load() != 1 || resumed.Load() != 2 || healthy.Load() != 2 || !valid(p, res.Hash) {
		t.Fatal(err, done, interrupted.Load(), resumed.Load(), healthy.Load())
	}
}

func TestMixedMirrorCorruptionIsDiscarded(t *testing.T) {
	data := make([]byte, parallelThreshold)
	bad := bytes.Repeat([]byte{1}, len(data))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := data
		if r.URL.Path == "/bad" {
			body = bad
		}
		http.ServeContent(w, r, "model", time.Time{}, bytes.NewReader(body))
	}))
	defer server.Close()
	p := filepath.Join(t.TempDir(), "model")
	res := resource{URL: server.URL + "/good", Size: int64(len(data)), Hash: fmt.Sprintf("%x", sha256.Sum256(data))}
	if err := fetch(t.Context(), p, res, nil, server.URL+"/bad"); err != errIntegrity {
		t.Fatal("expected checksum failure", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("published corrupt file")
	}
	if err := fetch(t.Context(), p, res, nil); err != nil || !valid(p, res.Hash) {
		t.Fatal("clean retry failed", err)
	}
}
