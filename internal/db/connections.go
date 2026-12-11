package db

import (
	"github.com/cptn73m0/openvpn-panel/internal/model"
)

func (s *Store) ConnectionCreate(cn, virtAddr, realAddr string) (int, error) {
	res, err := s.DB.Exec(
		`INSERT INTO connections (common_name, virtual_addr, real_addr, connected_at, bytes_in, bytes_out)
		 VALUES (?, ?, ?, datetime('now'), 0, 0)`, cn, virtAddr, realAddr)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	return int(id), err
}

func (s *Store) ConnectionEnd(id int, bytesIn, bytesOut int64) error {
	_, err := s.DB.Exec(
		`UPDATE connections SET disconnected_at = datetime('now'),
		 bytes_in = ?, bytes_out = ?,
		 duration_seconds = CAST(strftime('%s', 'now') - strftime('%s', connected_at) AS INTEGER)
		 WHERE id = ?`, bytesIn, bytesOut, id)
	return err
}

func (s *Store) ConnectionList(limit int) ([]model.Connection, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.DB.Query(
		`SELECT id, COALESCE(user_id, 0), common_name, COALESCE(virtual_addr, ''), COALESCE(real_addr, ''),
		 connected_at, COALESCE(disconnected_at, ''), COALESCE(bytes_in, 0), COALESCE(bytes_out, 0),
		 COALESCE(duration_seconds, 0)
		 FROM connections ORDER BY connected_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Connection
	for rows.Next() {
		var c model.Connection
		err := rows.Scan(&c.ID, &c.UserID, &c.CommonName, &c.VirtualAddr, &c.RealAddr,
			&c.ConnectedAt, &c.DisconnectedAt, &c.BytesIn, &c.BytesOut, &c.DurationSeconds)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) ConnectionCount() (int, error) {
	var count int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM connections`).Scan(&count)
	return count, err
}

func (s *Store) TrafficAdd(sample model.TrafficSample) error {
	_, err := s.DB.Exec(
		`INSERT INTO traffic_samples (connection_id, user_id, bytes_in, bytes_out)
		 VALUES (?, ?, ?, ?)`, sample.ConnectionID, sample.UserID, sample.BytesIn, sample.BytesOut)
	return err
}

func (s *Store) TrafficGet(period string) ([]model.TrafficSample, error) {
	rows, err := s.DB.Query(
		`SELECT id, connection_id, user_id, ts, bytes_in, bytes_out
		 FROM traffic_samples WHERE ts >= datetime('now', ?) ORDER BY ts`,
		"-"+period)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.TrafficSample
	for rows.Next() {
		var t model.TrafficSample
		if err := rows.Scan(&t.ID, &t.ConnectionID, &t.UserID, &t.Timestamp,
			&t.BytesIn, &t.BytesOut); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) SettingsGet(key string) (string, error) {
	var val string
	err := s.DB.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	return val, err
}

func (s *Store) SettingsSet(key, val string) error {
	_, err := s.DB.Exec(
		`INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)`, key, val)
	return err
}

func (s *Store) SettingsAll() (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}