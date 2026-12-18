package store

import (
	"fmt"
	"github.com/wuxie0ne/english-learner/internal/model"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestIndependentStore(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "english_learner.db")
	if err := os.WriteFile(old, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	open := func() *Store {
		s, err := Open(root)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	if rows, err := s.Recent(); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	for _, text := range []string{"draft", "", "最终输入"} {
		if err := s.SaveInput("a", text, ""); err != nil {
			t.Fatal(err)
		}
	}
	config := model.Settings{BaseURL: "http://localhost:1234/v1", Model: "default", Analysis: "other"}
	if err := s.SaveSettings(config); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveLookup("q", "check", "检查"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	defer s.Close()
	if got, err := s.Settings(); err != nil || got != config {
		t.Fatal("settings did not survive restart")
	}
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM records WHERE kind='lookup'").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if rows, err := s.Recent(); err != nil || !slices.Equal(rows, []string{"最终输入"}) {
		t.Fatal(rows, err)
	}
	if v, err := os.ReadFile(old); err != nil || string(v) != "unchanged" {
		t.Fatal("unrelated data changed")
	}
}

func TestDeliveryAndRetention(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for range 2 {
		if err := s.SaveInput("a", "原文", "English"); err != nil {
			t.Fatal(err)
		}
	}
	if rows, err := s.Recent(); err != nil || !slices.Equal(rows, []string{"English", "原文"}) {
		t.Fatal(rows, err)
	}
	for i := range 21 {
		if err := s.SaveInput(fmt.Sprint(i), fmt.Sprint(i), ""); err != nil {
			t.Fatal(err)
		}
	}
	if rows, err := s.Recent(); err != nil || len(rows) != 20 || rows[19] != "1" {
		t.Fatal(rows, err)
	}
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM records").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestInsightPositionAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if pos, err := s.InsightPosition(); err != nil || pos != nil {
		t.Fatal(pos, err)
	}
	want := InsightPosition{Screen: "external", X: 123, Y: 45}
	if err := s.SaveInsightPosition(want); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if pos, err := s.InsightPosition(); err != nil || pos == nil || *pos != want {
		t.Fatal(pos, err)
	}
}
