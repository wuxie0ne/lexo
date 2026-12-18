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
var shortSentence = regexp.MustCompile("^[A-Za-z]+[.!?]+$")
var before = regexp.MustCompile("[a-z]+$")
var after = regexp.MustCompile("^[a-z]+")

func indexLines(tx *sql.Tx, id, text string) error {
	for _, line := range splitSentence.FindAllString(text, -1) {
		line = strings.TrimSpace(line)
		if len(strings.Fields(line)) < 2 && !shortSentence.MatchString(line) {
			continue
		}
		if _, err := tx.Exec("INSERT INTO lines(event,english) VALUES(?,?)", id, line); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) initSearch() error {
	// Index v2 strips generated music markers from old translations. Rebuild
	// atomically from records so existing translations are available too.
	var count, version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if err := s.db.QueryRow("select count(*) from sqlite_master where name='lines'").Scan(&count); err != nil || (count != 0 && version >= 2) {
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
	if _, err = tx.Exec("DROP TABLE IF EXISTS lines"); err != nil {
		return err
	}
	if version < 2 {
		if _, err = tx.Exec("PRAGMA user_version = 2"); err != nil {
			return err
		}
	}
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
	return s.record(id, kind, source, result, english, "")
}

func (s *Store) record(id, kind, source, result, english, sentence string) error {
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
		if sentence != "" {
			// Only link a lookup to a known sentence, never to unrelated recent input.
			if _, err = tx.Exec(`INSERT INTO lookup_parent(event,parent)
                SELECT ?,event FROM lines WHERE english=? ORDER BY rowid DESC LIMIT 1`, id, sentence); err != nil {
				return err
			}
		}
		if err = indexLines(tx, id, english); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SentenceSuggestions matches an ordered phrase with a partial last word.
// Only ASCII tokens reach MATCH, never an arbitrary user expression.
func (s *Store) SentenceSuggestions(input string) ([]string, error) {
	lines := []string{}
	input = strings.TrimSpace(strings.ToLower(input))
	if len(input) < 2 || len(input) > 256 || strings.IndexFunc(input, func(r rune) bool { return r > 127 && r != '’' }) >= 0 {
		return lines, nil
	}
	words := token.FindAllString(input, -1)
	if len(words) == 0 {
		return lines, nil
	}
	phrase := strings.Join(words, " ")
	rows, err := s.reader.Query(`SELECT english FROM (
 SELECT english,rowid AS id FROM lines WHERE lines MATCH ? ORDER BY rowid DESC LIMIT 56
 ) ORDER BY (instr(lower(english),?)=1) DESC,id DESC`, `"`+phrase+`"*`, input)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, err
		}
		key := strings.ToLower(line)
		if !seen[key] {
			lines = append(lines, line)
			seen[key] = true
		}
		if len(lines) == 3 {
			break
		}
	}
	return lines, rows.Err()
}

// SentenceEvent associates guide analysis with the latest matching history
// item. Analyze still validates the full root before writing to that item.
func (s *Store) SentenceEvent(text string) string {
	var event string
	_ = s.reader.QueryRow("SELECT event FROM lines WHERE english=? ORDER BY rowid DESC LIMIT 1", text).Scan(&event)
	return event
}

type Hints struct {
	Words       []assist.Word
	Lines       []string
	Left, Right string
}

// Avoid retrieving unrelated sentences through a single common context
// word. A deliberate prefix search without surrounding text still works.
func weakContext(words, prev, next []string, q string) bool {
	if len(prev)+len(next) == 0 {
		return false
	}
	common := ""
	for _, w := range words {
		if len(q) >= 2 && strings.HasPrefix(w, q) {
			return false
		}
		if !slices.Contains(prev, w) && !slices.Contains(next, w) {
			continue
		}
		switch w {
		case "what", "who", "how", "why", "when", "where", "which", "the", "are", "was", "were", "and", "for", "you", "that", "this", "with", "can", "will", "have", "is", "a", "i", "to", "of", "in", "it", "do":
			if common != "" && common != w {
				return false
			}
			common = w
		default:
			return false
		}
	}
	return common != "" && (q != "" || len(prev)+len(next) > 1)
}

func (s *Store) Hints(left, right, boost string, previous ...string) (Hints, error) {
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
		if boost != "" {
			h.Lines = []string{boost}
		}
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
	boosted := map[string]bool{}
	for _, line := range splitSentence.FindAllString(boost, -1) {
		boosted[strings.ToLower(strings.TrimSpace(line))] = true
	}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return h, err
		}
		key := strings.ToLower(line)
		if n := seen[key]; n > 0 {
			hits[n-1].score++
			continue
		}
		words := token.FindAllString(key, -1)
		if !boosted[key] && weakContext(words, prev, next, q) {
			continue
		}
		seen[key] = len(hits) + 1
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
		// Prefer a matching sentence opening to incidental word matches.
		if len(left) >= 2 && strings.HasPrefix(key, strings.ToLower(strings.TrimSpace(left))) && strings.TrimSpace(left) != "" {
			best += 12
		}
		for _, w := range prev {
			if slices.Contains(words, w) {
				best += 5
			}
		}
		if boosted[key] {
			best += 20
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
			// A matching neighbour can disambiguate short abbreviations.
			if len(h.Words) > 0 && h.Words[0].Text == q && (len(q) > 2 || priority < 2 || b != "") {
				pos++
			}
			h.Words = slices.DeleteFunc(h.Words, func(v assist.Word) bool { return v.Text == best })
			h.Words = slices.Insert(h.Words, pos, w)
			h.Words = h.Words[:min(3, len(h.Words))]
			return true
		}
		if !promote(boost, true) && len(h.Lines) > 0 {
			promote(h.Lines[0], false)
		}
	}
	// Use the best sentence to disambiguate similar spellings mid-edit.
	if len(h.Words) > 1 && (len(h.Lines) > 0 || boost != "") {
		context := strings.ToLower(boost)
		if len(h.Lines) > 0 {
			context += " " + strings.ToLower(h.Lines[0])
		}
		present := map[string]bool{}
		for _, w := range token.FindAllString(context, -1) {
			present[w] = true
		}
		words := h.Words
		if words[1].Text == q {
			words = words[2:]
		} else if words[0].Text == q {
			words = words[1:]
		}
		sort.SliceStable(words, func(i, j int) bool { return present[words[i].Text] && !present[words[j].Text] })
	}
	return h, rows.Err()
}
