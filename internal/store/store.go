package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

type Store struct {
	db, reader *sql.DB
	mu         sync.Mutex
	active     string
	pending    []pendingAnalysis
}

func Open(configDir string) (*Store, error) {
	dir := filepath.Join(configDir, "Lexo")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "lexo.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(librarySchema + `
		CREATE TABLE IF NOT EXISTS insight_position (id INTEGER PRIMARY KEY, screen TEXT NOT NULL, x INTEGER NOT NULL, y INTEGER NOT NULL);
        CREATE TABLE IF NOT EXISTS settings (id INTEGER PRIMARY KEY, value TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS recent (
			id INTEGER PRIMARY KEY, session TEXT NOT NULL, slot TEXT NOT NULL, text TEXT NOT NULL,
			UNIQUE(session, slot)
		);
		CREATE TABLE IF NOT EXISTS records (
			id INTEGER PRIMARY KEY, event TEXT NOT NULL UNIQUE, kind TEXT NOT NULL,
			source TEXT NOT NULL, result TEXT NOT NULL, created INTEGER NOT NULL DEFAULT (unixepoch())
		);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err = s.initSearch(); err != nil {
		db.Close()
		return nil, err
	}
	reader, err := sql.Open("sqlite", filepath.Join(dir, "lexo.db")+"?_pragma=query_only(1)&_pragma=busy_timeout(100)")
	if err != nil {
		db.Close()
		return nil, err
	}
	reader.SetMaxOpenConns(1)
	s.reader = reader
	return s, nil
}

func (s *Store) Close() error { s.reader.Close(); return s.db.Close() }

func (s *Store) Recent() ([]string, error) {
	rows, err := s.db.Query(`SELECT text FROM recent ORDER BY id DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	texts := []string{}
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		texts = append(texts, text)
	}
	return texts, rows.Err()
}

// SaveInput updates one draft per activation. Only a delivered output becomes a record.
func (s *Store) SaveInput(session, draft, output string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if strings.TrimSpace(draft) == "" {
		_, err = tx.Exec(`DELETE FROM recent WHERE session=? AND slot='draft'`, session)
	} else {
		_, err = tx.Exec(`INSERT INTO recent(session,slot,text) VALUES(?,'draft',?)
			ON CONFLICT(session,slot) DO UPDATE SET text=excluded.text`, session, draft)
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(output) != "" {
		if _, err = tx.Exec(`INSERT OR IGNORE INTO recent(session,slot,text) VALUES(?,'output',?)`, session, output); err != nil {
			return err
		}
		if _, err = tx.Exec(`INSERT OR IGNORE INTO records(event,kind,source,result) VALUES(?,'output',?,?)`, session, draft, output); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM lines WHERE event=?", session); err != nil {
			return err
		}
		if err = indexLines(tx, session, output); err != nil {
			return err
		}
		for _, p := range s.pending {
			if p.q.Event == session && p.q.Root == output {
				if err = index(tx, p.q, p.a); err != nil {
					return err
				}
			}
		}
	}
	if _, err = tx.Exec(`DELETE FROM recent WHERE id NOT IN (SELECT id FROM recent ORDER BY id DESC LIMIT 20)`); err != nil {
		return err
	}
	return tx.Commit()
}
