package model

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type azureTransport func(*http.Request) (*http.Response, error)

func (f azureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestAzureTranslation(t *testing.T) {
	old := client
	defer func() { client = old }()
	calls := 0
	client = &http.Client{Transport: azureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.translator.azure.cn" || r.URL.Query().Get("to") != "en" || r.Header.Get("Ocp-Apim-Subscription-Key") != "test" {
			t.Fatal("bad route")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"translations":[{"text":"Hello"}]}]`))}, nil
	})}
	s := Settings{AzureKey: "test"}
	for range 2 {
		got, err := s.Generate(t.Context(), "你好")
		if err != nil || got[0] != "Hello" {
			t.Fatal(got, err)
		}
	}
	if err := s.Test(t.Context()); err != nil || calls != 2 {
		t.Fatal(calls, err)
	}
}
