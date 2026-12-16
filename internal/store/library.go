package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/wuxie0ne/english-learner/internal/model"
)

const librarySchema = `
CREATE TABLE IF NOT EXISTS analyses(event TEXT, english TEXT, context TEXT, version INTEGER, data TEXT, PRIMARY KEY(event,english,context));
CREATE TABLE IF NOT EXISTS terms(event TEXT, kind TEXT, term TEXT, PRIMARY KEY(event,kind,term));
CREATE TABLE IF NOT EXISTS learning(kind TEXT, term TEXT, status TEXT, PRIMARY KEY(kind,term));`

const version = 1

type Record struct {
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

func (s *Store) Library() (Library, error) {
	lib := Library{Records: []Record{}, Terms: []Term{}}
	rows, err := s.db.Query(`SELECT event,kind,source,result,created FROM records ORDER BY id DESC`)
	if err != nil {
		return lib, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.Event, &r.Kind, &r.Source, &r.Result, &r.Created); err != nil {
			return lib, err
		}
		r.English = r.Result
		if r.Kind == "lookup" {
			r.English = model.English(r.Source, r.Result)
			counts[normalize(r.English)]++
		}
		lib.Records = append(lib.Records, r)
	}
	if err := rows.Err(); err != nil {
		return lib, err
	}
	links, err := s.db.Query(`SELECT kind,term,coalesce(status,''),coalesce(event,'') FROM
  (SELECT kind,term FROM terms UNION SELECT kind,term FROM learning)
  LEFT JOIN learning USING(kind,term) LEFT JOIN terms USING(kind,term) ORDER BY kind,term`)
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
		n := len(lib.Terms)
		if n == 0 || lib.Terms[n-1].Term != t.Term || lib.Terms[n-1].Kind != t.Kind {
			t.Suggested = counts[t.Term] >= 2 && t.Status == ""
			t.Events = []string{}
			lib.Terms = append(lib.Terms, t)
		}
		if event != "" {
			item := &lib.Terms[len(lib.Terms)-1]
			item.Events = append(item.Events, event)
		}
	}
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
