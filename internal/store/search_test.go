package store

import (
	"fmt"
	"testing"
)

func TestHints(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.SaveLookup("a", "Could you please confirm the delivery date?", "确认"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"co", "confim", "confrim", "cnfrm", "could confirm date"} {
		h, e := s.Hints(q, "", "")
		if e != nil || len(h.Lines) != 1 {
			t.Fatal(q, h, e)
		}
	}
	h, e := s.Hints("Could you confi", "m the delivery date", "")
	if e != nil || len(h.Words) == 0 || h.Words[0].Text != "confirm" {
		t.Fatal(h, e)
	}
	if err = s.Delete("a"); err != nil {
		t.Fatal(err)
	}
	h, e = s.Hints("confirm", "", "")
	if e != nil || len(h.Lines) != 0 {
		t.Fatal(h, e)
	}
}

func TestUpgradeHistory(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveLookup("old", "确认日期", "Confirm the date. Check the address."); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("DROP TABLE lines"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h, err := s.Hints("confim", "", "")
	if err != nil || len(h.Lines) != 1 || h.Lines[0] != "Confirm the date." {
		t.Fatal(h, err)
	}
	if err = s.Record("new", "translation", "核实", "Please verify the result.", "Please verify the result."); err != nil {
		t.Fatal(err)
	}
	h, err = s.Hints("verify", "", "")
	if err != nil || len(h.Lines) != 1 {
		t.Fatal(h, err)
	}
}
func BenchmarkPersonalHistory(b *testing.B) {
	for _, size := range []int{10000, 100000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			s, err := Open(b.TempDir())
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			tx, _ := s.db.Begin()
			for i := range size {
				line := fmt.Sprintf("Please review example %d.", i)
				if i%20 == 0 {
					line = fmt.Sprintf("Could you please confirm the delivery date for order %d?", i)
				}
				if err := indexLines(tx, fmt.Sprint(i), line); err != nil {
					b.Fatal(err)
				}
			}
			if err = tx.Commit(); err != nil {
				b.Fatal(err)
			}
			s.Hints("confim", "", "")
			b.ResetTimer()
			for b.Loop() {
				h, err := s.Hints("Could you please confi", "m the delivery date", "")
				if err != nil || len(h.Lines) != 3 {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestGuideWithoutHistory(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, pair := range [][2]string{{"confim", ""}, {"please confi", "m date"}, {"co", ""}} {
		h, err := s.Hints(pair[0], pair[1], "")
		if err != nil || len(h.Words) == 0 || len(h.Lines) != 0 || (pair[0] != "co" && h.Words[0].Text != "confirm") {
			t.Fatal(pair, h, err)
		}
	}
}

func TestExactHintStaysFirstWithTarget(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h, err := s.Hints("please confi", "rm", "Await confirmation.")
	if err != nil || len(h.Words) != 3 || h.Words[0].Text != "confirm" || h.Words[1].Text != "confirmation" {
		t.Fatal(h.Words, err)
	}
}

func TestPersonalPrefixOutsideDictionaryTopThree(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.SaveLookup("x", "Please configure the network.", "请配置网络。"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ left, right, target, want string }{
		{"please co", "", "", "configure"},
		{"co", " the network", "", "configure"},
		{"please co", "", "Please confirm the date.", "confirm"},
		{"please con", "", "Consider this. Please configure it.", "configure"},
	} {
		h, err := s.Hints(c.left, c.right, c.target)
		if err != nil || len(h.Words) != 3 {
			t.Fatal(c, err, h)
		}
		i := 0
		if h.Words[0].Text == "co" || h.Words[0].Text == "con" {
			i++
		}
		if h.Words[i].Text != c.want {
			t.Fatal(c, h.Words)
		}
	}
}
