package speech

import (
	"encoding/binary"
	"github.com/wuxie0ne/english-learner/internal/memo"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeTTS func(*http.Request) (*http.Response, error)

func (f fakeTTS) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMiMoCache(t *testing.T) {
	old, cache := httpClient, audioCache
	defer func() { httpClient = old; audioCache = cache }()
	audioCache = memo.New(10, 1024)
	calls := 0
	httpClient = &http.Client{Transport: fakeTTS(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != endpoint || r.Header.Get("Authorization") != "Bearer test" {
			t.Fatal("wrong voice endpoint or key")
		}
		body := `data: {"choices":[{"delta":{"audio":{"data":"AQI="}}}]}

`
		if calls > 1 {
			body += "data: [DONE]\n"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	m := MiMo{Key: "test"}
	if _, err := m.Synthesize(t.Context(), "hello"); err == nil {
		t.Fatal("truncated audio accepted")
	}
	for range 2 {
		b, err := m.Synthesize(t.Context(), "hello")
		if err != nil || len(b) != 46 || binary.LittleEndian.Uint32(b[24:]) != 24000 || b[45] != 2 {
			t.Fatal("bad WAV", err)
		}
	}
	if calls != 2 {
		t.Fatal("uncached", calls)
	}
	m.Voice = "Milo"
	if _, err := m.Synthesize(t.Context(), "hello"); err != nil || calls != 3 {
		t.Fatal("voice isolation")
	}
	m.Style = "Slow"
	if _, err := m.Synthesize(t.Context(), "hello"); err != nil || calls != 4 {
		t.Fatal("style isolation")
	}
}
