package offline

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVerifiedDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("abc")) }))
	defer server.Close()
	p := filepath.Join(t.TempDir(), "nested", "model")
	r := resource{URL: server.URL, Hash: "wrong"}
	if fetch(t.Context(), p, r, nil) == nil {
		t.Fatal("bad checksum")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("partial file")
	}
	r.Hash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if err := fetch(t.Context(), p, r, nil); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if err := fetch(t.Context(), p, r, nil); err != nil {
		t.Fatal(err)
	}
}
func TestNoImplicitDownload(t *testing.T) {
	s := New(t.TempDir())
	defer s.Close()
	if _, err := s.Translate(t.Context(), "你好", true); err == nil {
		t.Fatal("not installed")
	}
}
func TestLocalInference(t *testing.T) {
	dir := os.Getenv("LEXO_TEST_MODELS")
	if dir == "" {
		t.Skip("optional model test")
	}
	s := New(dir)
	defer s.Close()
	manifest, _ := resources.ReadFile("assets.json")
	var assets map[string]resource
	if err := json.Unmarshal(manifest, &assets); err != nil {
		t.Fatal(err)
	}
	for name, r := range assets {
		if !valid(s.path(name), r.Hash) {
			t.Fatal(name)
		}
	}
	for _, q := range installProbes {
		start := time.Now()
		v, err := s.request(t.Context(), q.task, q.text, 1, true)
		if err != nil || q.task == "speech" && len(v.PCM) < 4800 || q.task != "speech" && v.Text == "" {
			t.Fatal(q.task, err)
		}
		t.Log(q.task, v.Text, len(v.PCM), time.Since(start))
	}
	// Both prompts previously ran the greedy decoder until timeout.
	for _, prompt := range []string{"Hello", "Hi"} {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		v, err := s.request(ctx, "en-zh", prompt, 1, true)
		cancel()
		if err != nil || v.Text == "" || strings.Count(v.Text, "你好") > 1 || strings.Count(v.Text, "嗨") > 1 {
			t.Fatalf("%s: %q (%v)", prompt, v.Text, err)
		}
		t.Log(prompt, v.Text)
	}
	s.stop()
	if !strings.Contains(string(s.stderr), "en-zh +") || !strings.Contains(string(s.stderr), "生成译文") {
		t.Fatal("missing probe timings")
	}
}
