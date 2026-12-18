package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/wuxie0ne/english-learner/internal/assist"
	"github.com/wuxie0ne/english-learner/internal/model"
)

const librarySchema = `
CREATE TABLE IF NOT EXISTS lookup_parent(event TEXT PRIMARY KEY, parent TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS analyses(event TEXT, english TEXT, context TEXT, version INTEGER, data TEXT, PRIMARY KEY(event,english,context));
CREATE TABLE IF NOT EXISTS terms(event TEXT, kind TEXT, term TEXT, PRIMARY KEY(event,kind,term));
CREATE TABLE IF NOT EXISTS learning(kind TEXT, term TEXT, status TEXT, PRIMARY KEY(kind,term));`

const version = 1

type Record struct {
	Parent  string `json:"parent,omitempty"`
	Event   string `json:"event"`
	Kind    string `json:"kind"`
	Source  string `json:"source"`
	Result  string `json:"result"`
	English string `json:"english"`
	Created int64  `json:"created"`
}
type Term struct {
	Kind      string   `json:"kind"`
	Term      string   `json:"term"`
	Status    string   `json:"status"`
	Events    []string `json:"events"`
	Suggested bool     `json:"suggested"`
}
type Library struct {
	Records []Record `json:"records"`
	Terms   []Term   `json:"terms"`
}

// Older offline translations sometimes contain subtitle music markers.
// Keep raw records intact and preserve symbols supplied by the writer.
func displayResult(kind, source, result string) string {
	const notes = "♪♫♬♩"
	if (kind == "translation" || kind == "lookup") && !strings.ContainsAny(source, notes) && strings.ContainsAny(result, notes) {
		if clean := strings.Trim(result, notes+" \t\r\n"); clean != "" {
			return clean
		}
	}
	return result
}

func (s *Store) Library() (Library, error) {
	lib := Library{Records: []Record{}, Terms: []Term{}}
	rows, err := s.db.Query(`SELECT event,kind,source,result,created,coalesce(parent,'') FROM records LEFT JOIN lookup_parent USING(event) ORDER BY id DESC`)
	if err != nil {
		return lib, err
	}
	defer rows.Close()
	counts := map[string]int{}
	// Rebuild dictionary links from history so earlier offline queries work too.
	// A later analysis may already have indexed the same term for this event.
	type key struct{ kind, term string }
	type entry struct {
		term Term
		seen map[string]bool
	}
	items := map[key]*entry{}
	link := func(kind, term, event, status string) {
		k := key{kind, term}
		item := items[k]
		if item == nil {
			item = &entry{Term{Kind: kind, Term: term, Events: []string{}}, map[string]bool{}}
			items[k] = item
		}
		if status != "" {
			item.term.Status = status
		}
		if event != "" && !item.seen[event] {
			item.seen[event] = true
			item.term.Events = append(item.term.Events, event)
		}
	}
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.Event, &r.Kind, &r.Source, &r.Result, &r.Created, &r.Parent); err != nil {
			return lib, err
		}
		r.Result = displayResult(r.Kind, r.Source, r.Result)
		r.English = r.Result
		if r.Kind == "lookup" {
			r.English = model.English(r.Source, r.Result)
			term := normalize(r.English)
			counts[term]++
			if _, ok := assist.Exact(term); ok {
				kind := "word"
				if strings.Contains(term, " ") {
					kind = "expression"
				}
				link(kind, term, r.Event, "")
			}
		}
		lib.Records = append(lib.Records, r)
	}
	if err := rows.Err(); err != nil {
		return lib, err
	}
	links, err := s.db.Query(`SELECT kind,term,coalesce(status,''),coalesce(event,'') FROM
  (SELECT kind,term FROM terms UNION SELECT kind,term FROM learning)
  LEFT JOIN learning USING(kind,term) LEFT JOIN terms USING(kind,term)`)
	if err != nil {
		return lib, err
	}
	defer links.Close()
	for links.Next() {
		var t Term
		var event string
		if err := links.Scan(&t.Kind, &t.Term, &t.Status, &event); err != nil {
			return lib, err
		}
		link(t.Kind, t.Term, event, t.Status)
	}
	for _, item := range items {
		t := item.term
		t.Suggested = counts[t.Term] >= 2 && t.Status == ""
		lib.Terms = append(lib.Terms, t)
	}
	sort.Slice(lib.Terms, func(i, j int) bool {
		a, b := lib.Terms[i], lib.Terms[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Term < b.Term
	})
	return lib, links.Err()
}

func normalize(text string) string { return strings.ToLower(strings.Join(strings.Fields(text), " ")) }
func (s *Store) Learn(kind, term, status string) error {
	if kind != "word" && kind != "expression" || normalize(term) == "" {
		return errors.New("无效学习项")
	}
	if status == "" {
		_, err := s.db.Exec(`DELETE FROM learning WHERE kind=? AND term=?`, kind, normalize(term))
		return err
	}
	if status != "review" && status != "mastered" && status != "unknown" {
		return errors.New("无效熟悉度")
	}
	_, err := s.db.Exec(`INSERT OR REPLACE INTO learning VALUES(?,?,?)`, kind, normalize(term), status)
	return err
}
func (s *Store) Delete(event string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM lookup_parent WHERE event=? OR parent=?", event, event); err != nil {
		return err
	}
	for _, table := range []string{"terms", "analyses", "lines", "records"} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE event=?", event); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type pendingAnalysis struct {
	q model.Study
	a model.Analysis
}

// A candidate preview is never persisted until its exact English is delivered.
func (s *Store) Analyze(ctx context.Context, q model.Study, fetch func(context.Context, model.Study) (model.Analysis, error)) (model.Analysis, error) {
	var a model.Analysis
	var raw string
	err := s.db.QueryRow(`SELECT data FROM analyses WHERE english=? AND context=? AND version=? LIMIT 1`, q.English, q.Context, version).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return a, err
	}
	if err != nil || json.Unmarshal([]byte(raw), &a) != nil || !a.Valid(q.English) {
		a, err = fetch(ctx, q)
		if err != nil {
			return model.Analysis{}, err
		}
		if !a.Valid(q.English) {
			return model.Analysis{}, errors.New("无效解析")
		}
	}
	if q.Event == "" {
		return a, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var kind, source, result string
	err = s.db.QueryRow(`SELECT kind,source,result FROM records WHERE event=?`, q.Event).Scan(&kind, &source, &result)
	if errors.Is(err, sql.ErrNoRows) {
		if q.Preview && q.Event == s.active && len(s.pending) < 24 {
			s.pending = append(s.pending, pendingAnalysis{q, a})
		}
		return a, nil
	}
	if err != nil {
		return a, err
	}
	result = displayResult(kind, source, result)
	if kind == "lookup" {
		result = model.English(source, result)
	}
	if result != q.Root {
		return a, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return a, err
	}
	defer tx.Rollback()
	if err = index(tx, q, a); err != nil {
		return a, err
	}
	return a, tx.Commit()
}
func (s *Store) StartSession(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != s.active {
		s.active = id
		s.pending = nil
	}
}

func index(tx *sql.Tx, q model.Study, a model.Analysis) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT OR REPLACE INTO analyses VALUES(?,?,?,?,?)`, q.Event, q.English, q.Context, version, string(data)); err != nil {
		return err
	}
	for kind, items := range map[string][]model.Pair{"word": a.Words, "expression": a.Expressions} {
		if kind == a.Kind {
			items = append(items, model.Pair{En: a.Text})
		}
		for _, item := range items {
			if _, err = tx.Exec(`INSERT OR IGNORE INTO terms VALUES(?,?,?)`, q.Event, kind, normalize(item.En)); err != nil {
				return err
			}
		}
	}
	return nil
}
