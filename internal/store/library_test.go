package store

import (
	"context"
	"github.com/wuxie0ne/english-learner/internal/model"
	"testing"
)

func TestLearning(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func() Library { lib, err := s.Library(); must(err); return lib }
	calls := 0
	fetch := func(_ context.Context, q model.Study) (model.Analysis, error) {
		calls++
		if calls == 1 {
			return model.Analysis{}, nil
		}
		return model.Analysis{Text: q.English, Meaning: "弄清楚", Kind: "expression", Examples: []model.Pair{{En: "figure out why", Zh: "搞清楚原因"}}}, nil
	}
	run := func(id, text, context string) error {
		_, err := s.Analyze(t.Context(), model.Study{Preview: true, Event: id, English: text, Root: text, Context: context}, fetch)
		return err
	}
	s.StartSession("a")
	if run("a", "figure out", "") == nil {
		t.Fatal("invalid result accepted")
	}
	must(run("a", "figure out", ""))
	must(run("a", "work out", ""))
	if len(read().Terms) != 0 {
		t.Fatal("unconfirmed")
	}
	must(s.SaveInput("a", "弄清楚", "figure out"))
	if lib := read(); len(lib.Terms) != 1 || lib.Terms[0].Term != "figure out" || lib.Terms[0].Status != "" {
		t.Fatal(lib)
	}
	for _, id := range []string{"b", "c"} {
		must(s.SaveLookup(id, "figure out", "弄清楚"))
		must(run(id, "figure out", ""))
	}
	if calls != 3 {
		t.Fatal("identical context not cached", calls)
	}
	must(run("b", "figure out", "different"))
	must(run("b", "figure out", "different"))
	if calls != 4 {
		t.Fatal("cache not isolated", calls)
	}
	item := read().Terms[0]
	if !item.Suggested || len(item.Events) != 3 || item.Status != "" {
		t.Fatal(item)
	}
	must(s.Learn("expression", item.Term, "review"))
	must(s.Learn("expression", item.Term, "mastered"))
	if read().Terms[0].Suggested {
		t.Fatal("mastered")
	}
	must(s.Delete("b"))
	if len(read().Terms[0].Events) != 2 {
		t.Fatal("lost other contexts")
	}
	must(s.Delete("a"))
	must(s.Delete("c"))
	item = read().Terms[0]
	if len(item.Events) != 0 || item.Status != "mastered" {
		t.Fatal(item)
	}
	must(s.SaveInput("d", "问", "ask"))
	if calls != 4 || len(read().Terms) != 1 {
		t.Fatal("unexpected automatic analysis")
	}
}

func TestOfflineLookupLinks(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for id, text := range []string{" Confirm ", "confirm", "make sure", "Please confirm."} {
		must(s.SaveLookup(string(rune('a'+id)), text, "确认"))
	}
	// The same word can be indexed again during full analysis.
	_, err = s.db.Exec("INSERT INTO terms VALUES('a','word','confirm')")
	must(err)
	lib, err := s.Library()
	must(err)
	if len(lib.Terms) != 2 || lib.Terms[0].Kind != "expression" || lib.Terms[1].Status != "" ||
		!lib.Terms[1].Suggested || len(lib.Terms[1].Events) != 2 {
		t.Fatal(lib)
	}
	must(s.Learn("word", "Confirm", "review"))
	must(s.Delete("a"))
	lib, err = s.Library()
	must(err)
	if w := lib.Terms[1]; w.Status != "review" || w.Suggested || len(w.Events) != 1 || w.Events[0] != "b" {
		t.Fatal(w)
	}
}
