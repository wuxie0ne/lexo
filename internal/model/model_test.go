package model

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	const text = "请检查 main.go，不要改 API。\n1. 保留 `foo()`"
	responses := map[string]string{"default": "OK", "fast": `["Check main.go without changing the API.\n1. Keep ` + "`foo()`" + `"]`, "study": "检查"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string
			Messages []struct{ Role, Content string }
		}
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "" || json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 2 {
			t.Error("unexpected request")
			w.WriteHeader(400)
			return
		}
		if body.Model == "fast" && (body.Messages[1].Content != text || body.Messages[1].Role != "user") {
			t.Error("user text changed")
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": responses[body.Model]}}}})
	}))
	defer server.Close()
	s := Settings{BaseURL: server.URL + "/v1/", Model: "default", Translation: "fast", Analysis: "study"}
	if err := s.Test(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Generate(t.Context(), text); err != nil || len(got) != 1 || !strings.Contains(got[0], "\n1. Keep") {
		t.Fatal(got, err)
	}
	if got, err := s.Lookup(t.Context(), "check"); err != nil || got != "检查" {
		t.Fatal(got, err)
	}
}

func TestRejectInvalidResponses(t *testing.T) {
	for _, result := range []string{"[]", `["a","b","c","d"]`, `[" "]`, "bad", "denied"} {
		t.Run(result, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("missing authentication")
				}
				if result == "denied" {
					http.Error(w, "test-token private", 401)
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": result}}}})
			}))
			defer server.Close()
			s := Settings{BaseURL: server.URL, Model: "test", Key: "test-token"}
			if _, err := s.Generate(t.Context(), "private"); err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "test-token") {
				t.Fatal("invalid response accepted or leaked")
			}
		})
	}
}

func TestLocalPreferences(t *testing.T) {
	s := Settings{Hotkey: "CmdOrCtrl+Shift+L", Rate: 1.2}
	if s.ValidateForSave() != nil || s.Validate() == nil {
		t.Fatal("local settings must not enable API calls")
	}
	s.Model = "incomplete"
	if s.ValidateForSave() == nil {
		t.Fatal("partial config")
	}
}

func TestCachedTranslations(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `["Hello"]`}}}})
	}))
	defer srv.Close()
	s := Settings{BaseURL: srv.URL, Model: "model"}
	for range 2 {
		if _, err := s.Generate(t.Context(), "你好"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Lookup(t.Context(), "你好"); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	s.Analysis = "other"
	if _, err := s.Lookup(t.Context(), "你好"); err != nil || calls != 3 {
		t.Fatal(err, calls)
	}
	for range 2 {
		if err := s.Test(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 5 {
		t.Fatal("connection test must bypass cache")
	}
}
