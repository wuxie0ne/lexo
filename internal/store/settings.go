package store

import (
	"database/sql"
	"encoding/json"
	"github.com/wuxie0ne/english-learner/internal/model"
)

func (s *Store) Settings() (model.Settings, error) {
	var settings model.Settings
	var raw string
	err := s.db.QueryRow("SELECT value FROM settings WHERE id=1").Scan(&raw)
	if err == sql.ErrNoRows {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	err = json.Unmarshal([]byte(raw), &settings)
	return settings, err
}

func (s *Store) SaveSettings(settings model.Settings) error {
	if err := settings.ValidateForSave(); err != nil {
		return err
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT OR REPLACE INTO settings VALUES(1,?)", string(data))
	return err
}

func (s *Store) SaveLookup(event, source, result string) error {
	return s.SaveSentenceLookup(event, source, result, "")
}

func (s *Store) SaveSentenceLookup(event, source, result, sentence string) error {
	return s.record(event, "lookup", source, result, model.English(source, result), sentence)
}
