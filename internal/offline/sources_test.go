package offline

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSourceModes(t *testing.T) {
	bad := errors.New("failure")
	for _, tc := range []struct {
		mode   sourceMode
		want   string
		failed bool
	}{{mirror, "m", true}, {auto, "mo", false}, {official, "o", false}, {"bad", "", true}} {
		var calls string
		err := tc.mode.try(t.Context(), func(local bool) error {
			if local {
				calls += "m"
				return bad
			}
			calls += "o"
			return nil
		})
		if calls != tc.want || (err != nil) != tc.failed {
			t.Error(tc.mode, calls, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	n := 0
	_ = auto.try(ctx, func(bool) error { cancel(); n++; return bad })
	if n != 1 {
		t.Fatal("retried after cancellation")
	}
	if e := auto.try(t.Context(), func(local bool) error {
		if !local {
			t.Fatal("unexpected fallback")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}
func TestMirrorManifest(t *testing.T) {
	raw, e := resources.ReadFile("assets.json")
	if e != nil {
		t.Fatal(e)
	}
	var assets map[string]resource
	if e = json.Unmarshal(raw, &assets); e != nil {
		t.Fatal(e)
	}
	for name, r := range assets {
		url, _ := mirrorURL(r.URL)
		want := "https://gh-proxy.com/" + r.URL
		if pair, path, ok := strings.Cut(name, "/"); ok {
			want = "https://modelscope.cn/models/Xenova/opus-mt-" + pair + "/resolve/master/" + path
		}
		if r.Size <= 0 || len(mirror.mirrors(r.URL)) < 2 || len(official.mirrors(r.URL)) != 0 {
			t.Error(name, "unexpected mirror policy")
		}
		if strings.Contains(name, "/") && (strings.Contains(strings.Join(mirror.mirrors(r.URL), " "), "hf-mirror.com") || !strings.Contains(strings.Join(auto.mirrors(r.URL), " "), "hf-mirror.com")) {
			t.Error(name, "HF Mirror policy")
		}
		if url != want || len(r.Hash) != 64 {
			t.Error(name, url)
		}
	}
	for _, r := range wheels {
		url, _ := mirrorURL(r.URL)
		if r.Size < parallelThreshold || len(mirror.mirrors(r.URL)) < 2 || !strings.HasPrefix(url, nju+"/pypi/web/packages/") || len(r.Hash) != 64 {
			t.Error(url)
		}
	}
	if url, _ := mirrorURL("https://example.org/other"); url != "" {
		t.Fatal(url)
	}
}
func TestUVSources(t *testing.T) {
	t.Setenv("UV_INDEX_URL", "https://external.invalid")
	t.Setenv("UV_PYTHON_INSTALL_MIRROR", "https://external.invalid")
	s := New(t.TempDir())
	for _, m := range []bool{false, true} {
		env := strings.Join(s.uvEnv(m), "\n")
		if strings.Contains(env, "external.invalid") || strings.Contains(env, "UV_DEFAULT_INDEX="+njuIndex) != m || strings.Contains(env, "UV_PYTHON_INSTALL_MIRROR="+njuPython) != m {
			t.Fatal("incorrect uv source")
		}
	}
}
