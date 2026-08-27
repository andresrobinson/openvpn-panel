package db

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type SetupState struct {
	Mode     string `json:"mode"`
	Finished bool   `json:"finished"`
	Data     map[string]any `json:"data"`
}

func (s *Store) SetupGet() (SetupState, error) {
	var mode string
	var finished int
	var dataStr string
	err := s.DB.QueryRow(`SELECT mode, finished, data FROM setup WHERE id = 1`).Scan(&mode, &finished, &dataStr)
	if errors.Is(err, sql.ErrNoRows) {
		return SetupState{}, nil
	}
	if err != nil {
		return SetupState{}, err
	}
	st := SetupState{Mode: mode, Finished: finished == 1}
	json.Unmarshal([]byte(dataStr), &st.Data)
	if st.Data == nil {
		st.Data = map[string]any{}
	}
	return st, nil
}

func (s *Store) SetupSetMode(mode string) error {
	_, err := s.DB.Exec(`UPDATE setup SET mode = ?, updated_at = datetime('now') WHERE id = 1`, mode)
	return err
}

func (s *Store) SetupSetFinished(mode string, data map[string]any) error {
	b, _ := json.Marshal(data)
	_, err := s.DB.Exec(`UPDATE setup SET mode = ?, finished = 1, data = ?, updated_at = datetime('now') WHERE id = 1`, mode, string(b))
	return err
}

func (s *Store) SetupReset() error {
	_, err := s.DB.Exec(`UPDATE setup SET mode = '', finished = 0, data = '{}', updated_at = datetime('now') WHERE id = 1`)
	return err
}

func (s *Store) SetupIsFinished() bool {
	var finished int
	err := s.DB.QueryRow(`SELECT finished FROM setup WHERE id = 1`).Scan(&finished)
	return err == nil && finished == 1
}