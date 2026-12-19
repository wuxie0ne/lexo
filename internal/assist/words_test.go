package assist

import "testing"

func TestOffline(t *testing.T) {
	for _, q := range []string{"confirm", "confirmed", "make sure"} {
		w, ok := Exact(q)
		if !ok || w.Meaning == "" {
			t.Fatal(q, w)
		}
	}
	for _, q := range []string{"确认", "confim", "cnfrm", "confrim", "could you 确认", "confirn"} {
		found := false
		for _, w := range Suggest(q) {
			if w.Text == "confirm" && w.Phones != "" {
				found = true
			}
		}
		if !found {
			t.Error(q, Suggest(q))
		}
	}
}

func TestContinueTypingAfterExactMatch(t *testing.T) {
	for _, q := range []string{"confi", "confirm", "confirma", "hello", "work", "recieve", "test", "confirmation", "confirmed"} {
		words := Suggest(q)
		seen := map[string]bool{}
		for _, w := range words {
			seen[w.Text] = true
		}
		if len(words) != 3 || len(seen) != 3 {
			t.Errorf("%s: %v", q, seen)
		}
		if _, ok := Exact(q); ok && words[0].Text != q {
			t.Errorf("%s lost first place", q)
		}
	}
}

func TestProperNames(t *testing.T) {
	// chine and its plural are themselves valid dictionary matches.
	for _, q := range []string{"chine", "chines"} {
		if got := Suggest(q); len(got) < 2 || got[1].Spelling != "Chinese" {
			t.Errorf("%s: %+v", q, got)
		}
	}
	for q, want := range map[string]string{"china": "China", "CHINESE": "Chinese", "English": "English", "beijing": "Beijing", "japan": "Japan", "us": "us", "confirmed": "confirmed"} {
		w, ok := Exact(q)
		if !ok || w.Spelling != want || w.Meaning == "" {
			t.Errorf("%s: %+v", q, w)
		}
	}
	for q, want := range map[string]string{"CHINA": "China", "Chinese": "Chinese", "中国": "China", "中文": "Chinese"} {
		got := Suggest(q)
		if len(got) == 0 || got[0].Spelling != want || got[0].Phones == "" {
			t.Errorf("%s: %+v", q, got)
		}
	}
}
