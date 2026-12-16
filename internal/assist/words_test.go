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
