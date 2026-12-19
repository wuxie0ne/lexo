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

func TestTranslationSentences(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("PRAGMA user_version=0; INSERT INTO records(event,kind,source,result) VALUES('old','translation','你好','Hello.')"); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const line = "Please confirm the meeting time."
	for _, id := range []string{"a", "b"} {
		if err = s.Record(id, "translation", "请确认会议时间", line, line); err != nil {
			t.Fatal(err)
		}
	}
	for prefix, want := range map[string]string{"he": "Hello.", "PLEASE con": line, "meeting ti": line} {
		lines, err := s.SentenceSuggestions(prefix)
		if err != nil || len(lines) != 1 || lines[0] != want {
			t.Fatal(prefix, lines, err)
		}
		h, err := s.Hints(prefix, "", "")
		if err != nil || len(h.Lines) != 1 || h.Lines[0] != want {
			t.Fatal(prefix, h.Lines, err)
		}
		h, err = s.Hints(prefix, "", want)
		if err != nil || len(h.Lines) != 1 || h.Lines[0] != want {
			t.Fatal("boosted translation missing or duplicated", h.Lines, err)
		}
	}
	for _, id := range []string{"a", "b"} {
		if err = s.Delete(id); err != nil {
			t.Fatal(err)
		}
	}
	if lines, err := s.SentenceSuggestions("please"); err != nil || len(lines) != 0 {
		t.Fatal(lines, err)
	}
}

func TestGuideBoostAndMusicMarkers(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, text := range []string{"Please confirm the date.", "Please confirm the time.", "Please confirm the date."} {
		if err := s.Record(fmt.Sprint(i), "translation", "确认", text, text); err != nil {
			t.Fatal(err)
		}
	}
	h, err := s.Hints("please con", "", "Please confirm the time.")
	if err != nil || len(h.Lines) != 2 || h.Lines[0] != "Please confirm the time." {
		t.Fatal(h.Lines, err)
	}
	h, err = s.Hints("please con", "", "")
	if err != nil || len(h.Lines) != 2 || h.Lines[0] != "Please confirm the date." {
		t.Fatal(h.Lines, err)
	}
	if displayResult("translation", "今夜的晚风", "♪ Tonight's night wind ♪") != "Tonight's night wind" || displayResult("translation", "♪ 晚风 ♪", "♪ Wind ♪") != "♪ Wind ♪" {
		t.Fatal("wrong handling of music symbols")
	}
}

func TestContextBeforeAbbreviation(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, line := range []string{"What are you talking about?", "What color is the moon?", "The day is gray, guess what."} {
		if err := s.SaveLookup(fmt.Sprint(i), line, "例句"); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{"What are you talking a", "What are you talking ab"} {
		h, err := s.Hints(q, "", "")
		if err != nil || len(h.Lines) != 1 || h.Lines[0] != "What are you talking about?" {
			t.Fatal(h, err)
		}
		if q == "What are you talking ab" && (len(h.Words) < 2 || h.Words[0].Text != "about" || h.Words[1].Text != "ab") {
			t.Fatal(h)
		}
	}
	h, err := s.Hints("ab", "", "")
	if err != nil || len(h.Words) == 0 || h.Words[0].Text != "ab" {
		t.Fatal(h, err)
	}
}

func TestSentenceLookupParent(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	const line = "What are you talking about?"
	for _, id := range []string{"old", "new"} {
		if err = s.Record(id, "translation", "你在说什么", line, line); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.SaveSentenceLookup("word", "about", "关于", line); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	lib, err := s.Library()
	if err != nil || len(lib.Records) != 3 || lib.Records[0].Parent != "new" {
		t.Fatal(lib, err)
	}
	if err = s.Delete("new"); err != nil {
		t.Fatal(err)
	}
	lib, err = s.Library()
	if err != nil || len(lib.Records) != 2 || lib.Records[0].Parent != "" || lib.Records[0].English != "about" {
		t.Fatal(lib, err)
	}
}

func TestGuideProperNames(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h, err := s.Hints("chin", "", "")
	if err != nil || len(h.Words) != 3 || h.Words[0].Text != "chin" || h.Words[1].Spelling != "Chinese" || h.Words[2].Spelling != "China" {
		t.Fatal(h, err)
	}
	if err = s.SaveLookup("x", "Welcome to China!", "欢迎来到中国！"); err != nil {
		t.Fatal(err)
	}
	h, err = s.Hints("Welcome to chin", "", "")
	if err != nil || len(h.Lines) != 1 || len(h.Words) != 3 || h.Words[1].Spelling != "China" {
		t.Fatal(h, err)
	}
}
