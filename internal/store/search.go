package store

import (
	"database/sql"
	"github.com/wuxie0ne/english-learner/internal/assist"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var splitSentence = regexp.MustCompile("[^.!?\n]+[.!?]*")
var token = regexp.MustCompile("[a-z]+")
var before = regexp.MustCompile("[a-z]+$")
var after = regexp.MustCompile("^[a-z]+")

func indexLines(tx *sql.Tx, id, text string) error {
	for _, line := range splitSentence.FindAllString(text, -1) {
		line = strings.TrimSpace(line)
		if len(strings.Fields(line)) < 2 {
			continue
		}
		if _, err := tx.Exec("INSERT INTO lines(event,english) VALUES(?,?)", id, line); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) initSearch() error {
	var count int
	if err := s.db.QueryRow("select count(*) from sqlite_master where name='lines'").Scan(&count); err != nil || count != 0 {
		return err
	}
	lib, err := s.Library()
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("CREATE VIRTUAL TABLE lines USING fts5(event UNINDEXED,english,prefix='2 3 4')"); err != nil {
		return err
	}
	for i := len(lib.Records) - 1; i >= 0; i-- {
		r := lib.Records[i]
		if err = indexLines(tx, r.Event, r.English); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) Record(id, kind, source, result, english string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("INSERT OR IGNORE INTO records(event,kind,source,result) VALUES(?,?,?,?)", id, kind, source, result)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		if err = indexLines(tx, id, english); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type Hints struct {
	Words       []assist.Word
	Lines       []string
	Left, Right string
}

func (s *Store) Hints(left, right, exclude string, previous ...string) (Hints, error) {
	h := Hints{Left: left, Right: right, Lines: []string{}, Words: []assist.Word{}}
	l, r := strings.ToLower(left), strings.ToLower(right)
	a, b := before.FindString(l), after.FindString(r)
	q := a + b
	l = strings.TrimSuffix(l, a)
	r = strings.TrimPrefix(r, b)
	prev, next := token.FindAllString(l, -1), token.FindAllString(r, 4)
	prev = prev[max(0, len(prev)-5):]
	if len(q) >= 2 {
		h.Words = assist.Suggest(q)
	}
	keys := []string{}
	for _, w := range append(prev[:len(prev):len(prev)], next...) {
		if len(w) > 2 && w != "the" {
			keys = append(keys, "\""+w+"\"")
		}
	}
	boundary := len(keys)
	if len(q) >= 2 {
		keys = append(keys, "\""+q+"\"*")
	}
	for _, w := range h.Words {
		keys = append(keys, "\""+w.Base+"\"")
	}
	if len(keys) == 0 {
		return h, nil
	}
	// Limit each FTS posting list before scoring. A common prefix must not
	// force SQLite to compute BM25 for every matching row on every edit.
	var parts []string
	var args []any
	collect := func(expr string) {
		parts = append(parts, "SELECT * FROM (SELECT rowid AS id,english FROM lines WHERE lines MATCH ? ORDER BY rowid DESC LIMIT 56)")
		args = append(args, expr)
	}
	if boundary > 0 && boundary < len(keys) {
		collect(strings.Join(keys[:boundary], " AND ") + " AND (" + strings.Join(keys[boundary:], " OR ") + ")")
	}
	if boundary < len(keys) {
		collect(strings.Join(keys[boundary:], " OR "))
	}
	if boundary > 0 {
		if boundary > 1 {
			collect(strings.Join(keys[:boundary], " AND "))
		}
		collect(strings.Join(keys[:boundary], " OR "))
	}
	rows, err := s.reader.Query("SELECT english FROM ("+strings.Join(parts, " UNION ")+") ORDER BY id DESC", args...)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	type hit struct {
		text  string
		score int
	}
	var hits []hit
	seen := map[string]int{}
	for _, line := range splitSentence.FindAllString(exclude, -1) {
		seen[strings.ToLower(strings.TrimSpace(line))] = -1
	}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return h, err
		}
		key := strings.ToLower(line)
		if n := seen[key]; n != 0 {
			if n > 0 {
				hits[n-1].score += 1
			}
			continue
		}
		seen[key] = len(hits) + 1
		words := token.FindAllString(key, -1)
		best := 0
		for i, w := range words {
			score := 0
			if q != "" && strings.HasPrefix(w, q) {
				score = 30
			} else {
				for _, v := range h.Words {
					if v.Text == w || v.Base == w {
						score = 23
						break
					}
				}
			}
			for j := 1; j <= min(i, len(prev)); j++ {
				if words[i-j] != prev[len(prev)-j] {
					break
				}
				score += 18 / j
			}
			for j := 1; j <= min(len(words)-1-i, len(next)); j++ {
				if words[i+j] != next[j-1] {
					break
				}
				score += 18 / j
			}
			if score > best {
				best = score
			}
		}
		for _, w := range prev {
			if strings.Contains(key, w) {
				best += 5
			}
		}
		for i, t := range previous {
			if line == t {
				best += max(0, 4-i)
			}
		}
		hits = append(hits, hit{line, best})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	for _, v := range hits[:min(3, len(hits))] {
		h.Lines = append(h.Lines, v.text)
	}
	// A short prefix can have hundreds of matches. A word in the target or
	// after the same phrase in history may never reach the dictionary top three.
	if len(q) >= 2 {
		promote := func(sentence string, target bool) bool {
			best, priority := "", 0
			words := token.FindAllString(strings.ToLower(sentence), -1)
			for i, w := range words {
				if w == q || !strings.HasPrefix(w, q) {
					continue
				}
				score := 0
				if target {
					score++
				}
				if i > 0 && len(prev) > 0 && words[i-1] == prev[len(prev)-1] {
					score += 2
				}
				if i+1 < len(words) && len(next) > 0 && words[i+1] == next[0] {
					score += 2
				}
				if score > priority {
					if _, ok := assist.Exact(w); ok {
						best, priority = w, score
					}
				}
			}
			if best == "" {
				return false
			}
			w, _ := assist.Exact(best)
			pos := 0
			if len(h.Words) > 0 && h.Words[0].Text == q {
				pos++
			}
			h.Words = slices.DeleteFunc(h.Words, func(v assist.Word) bool { return v.Text == best })
			h.Words = slices.Insert(h.Words, pos, w)
			h.Words = h.Words[:min(3, len(h.Words))]
			return true
		}
		if !promote(exclude, true) && len(h.Lines) > 0 {
			promote(h.Lines[0], false)
		}
	}
	// Use the best sentence to disambiguate similar spellings mid-edit.
	if len(h.Words) > 1 && (len(h.Lines) > 0 || exclude != "") {
		context := strings.ToLower(exclude)
		if len(h.Lines) > 0 {
			context += " " + strings.ToLower(h.Lines[0])
		}
		present := map[string]bool{}
		for _, w := range token.FindAllString(context, -1) {
			present[w] = true
		}
		words := h.Words
		if words[0].Text == q {
			words = words[1:]
		}
		sort.SliceStable(words, func(i, j int) bool { return present[words[i].Text] && !present[words[j].Text] })
	}
	return h, rows.Err()
}
