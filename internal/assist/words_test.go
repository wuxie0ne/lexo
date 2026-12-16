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
