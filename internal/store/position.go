package store

import "database/sql"

// Offsets are logical pixels relative to the monitor's work area.
type InsightPosition struct {
	Screen string
	X, Y   int
}

func (s *Store) SaveInsightPosition(p InsightPosition) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO insight_position(id,screen,x,y) VALUES(1,?,?,?)", p.Screen, p.X, p.Y)
	return err
}

func (s *Store) InsightPosition() (*InsightPosition, error) {
	var p InsightPosition
	err := s.db.QueryRow("SELECT screen,x,y FROM insight_position WHERE id=1").Scan(&p.Screen, &p.X, &p.Y)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}
