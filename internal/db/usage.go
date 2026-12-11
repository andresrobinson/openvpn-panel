package db

import (
	"database/sql"
	"time"
)

const tsLayout = "2006-01-02 15:04:05"

// OpenConn is a connection row that has no end time yet.
type OpenConn struct {
	ID         int
	CommonName string
	RealAddr   string
}

func nullInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

// ConnectionStart records a session. userID 0 means the common name has no panel user.
func (s *Store) ConnectionStart(cn string, userID int, virtAddr, realAddr string, at time.Time) (int, error) {
	res, err := s.DB.Exec(`INSERT INTO connections (user_id, common_name, virtual_addr, real_addr, connected_at, bytes_in, bytes_out)
		VALUES (?, ?, ?, ?, ?, 0, 0)`, nullInt(userID), cn, virtAddr, realAddr, at.UTC().Format(tsLayout))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	return int(id), err
}

// ConnectionFinish closes a session with its final counters.
func (s *Store) ConnectionFinish(id int, bytesIn, bytesOut int64, at time.Time) error {
	_, err := s.DB.Exec(`UPDATE connections SET disconnected_at = ?, bytes_in = ?, bytes_out = ?,
		duration_seconds = MAX(0, CAST(strftime('%s', ?) - strftime('%s', connected_at) AS INTEGER)) WHERE id = ?`,
		at.UTC().Format(tsLayout), bytesIn, bytesOut, at.UTC().Format(tsLayout), id)
	return err
}

// ConnectionAbandon closes a session whose final counters are unknown (the panel was down).
func (s *Store) ConnectionAbandon(id int, at time.Time) error {
	_, err := s.DB.Exec(`UPDATE connections SET disconnected_at = ?,
		duration_seconds = MAX(0, CAST(strftime('%s', ?) - strftime('%s', connected_at) AS INTEGER)) WHERE id = ?`,
		at.UTC().Format(tsLayout), at.UTC().Format(tsLayout), id)
	return err
}

// ConnectionTouch updates the running counters of an open session.
func (s *Store) ConnectionTouch(id int, bytesIn, bytesOut int64) error {
	_, err := s.DB.Exec(`UPDATE connections SET bytes_in = ?, bytes_out = ? WHERE id = ?`, bytesIn, bytesOut, id)
	return err
}

func (s *Store) ConnectionsOpen() ([]OpenConn, error) {
	rows, err := s.DB.Query(`SELECT id, common_name, COALESCE(real_addr, '') FROM connections WHERE disconnected_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OpenConn
	for rows.Next() {
		var c OpenConn
		if err := rows.Scan(&c.ID, &c.CommonName, &c.RealAddr); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// TrafficSampleAdd stores the bytes moved by one session since its previous sample.
func (s *Store) TrafficSampleAdd(connID, userID int, bytesIn, bytesOut int64, at time.Time) error {
	_, err := s.DB.Exec(`INSERT INTO traffic_samples (connection_id, user_id, ts, bytes_in, bytes_out) VALUES (?, ?, ?, ?, ?)`,
		connID, nullInt(userID), at.UTC().Format(tsLayout), bytesIn, bytesOut)
	return err
}

// UsagePurge deletes samples and finished sessions older than the given number of days.
func (s *Store) UsagePurge(days int) error {
	cut := time.Now().UTC().AddDate(0, 0, -days).Format(tsLayout)
	if _, err := s.DB.Exec(`DELETE FROM traffic_samples WHERE ts < ?`, cut); err != nil {
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM connections WHERE disconnected_at IS NOT NULL AND disconnected_at < ?`, cut)
	return err
}

type TrafficBucket struct {
	Bucket string
	In     int64
	Out    int64
}

// TrafficBuckets sums samples since `since`, grouped by the strftime format (hour or day).
func (s *Store) TrafficBuckets(since time.Time, format string) ([]TrafficBucket, error) {
	rows, err := s.DB.Query(`SELECT strftime(?, ts) b, COALESCE(SUM(bytes_in),0), COALESCE(SUM(bytes_out),0)
		FROM traffic_samples WHERE ts >= ? GROUP BY b ORDER BY b`, format, since.UTC().Format(tsLayout))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrafficBucket
	for rows.Next() {
		var b TrafficBucket
		if err := rows.Scan(&b.Bucket, &b.In, &b.Out); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

type Session struct {
	CommonName string
	Start, End time.Time
}

// SessionsSince returns sessions that overlap [since, now]. Open sessions end now.
func (s *Store) SessionsSince(since time.Time) ([]Session, error) {
	rows, err := s.DB.Query(`SELECT common_name, connected_at, COALESCE(disconnected_at, ?) FROM connections
		WHERE COALESCE(disconnected_at, ?) >= ?`, time.Now().UTC().Format(tsLayout), time.Now().UTC().Format(tsLayout), since.UTC().Format(tsLayout))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var cn, a, b string
		if err := rows.Scan(&cn, &a, &b); err != nil {
			return nil, err
		}
		st, e1 := time.ParseInLocation(tsLayout, a, time.UTC)
		en, e2 := time.ParseInLocation(tsLayout, b, time.UTC)
		if e1 != nil || e2 != nil {
			continue
		}
		out = append(out, Session{cn, st, en})
	}
	return out, rows.Err()
}

type TopUser struct {
	Name     string
	In, Out  int64
	Sessions int
}

func (s *Store) TopUsers(since time.Time, limit int) ([]TopUser, error) {
	rows, err := s.DB.Query(`SELECT c.common_name, COALESCE(SUM(t.bytes_in),0), COALESCE(SUM(t.bytes_out),0), COUNT(DISTINCT c.id)
		FROM traffic_samples t JOIN connections c ON c.id = t.connection_id
		WHERE t.ts >= ? GROUP BY c.common_name ORDER BY SUM(t.bytes_in + t.bytes_out) DESC LIMIT ?`,
		since.UTC().Format(tsLayout), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopUser
	for rows.Next() {
		var u TopUser
		if err := rows.Scan(&u.Name, &u.In, &u.Out, &u.Sessions); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

var _ = sql.ErrNoRows

// LastSeen maps each common name to when it was last connected ("" while connected now).
func (s *Store) LastSeen() (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT common_name, MAX(COALESCE(disconnected_at, 'now')) FROM connections GROUP BY common_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var cn, ts string
		if err := rows.Scan(&cn, &ts); err != nil {
			return nil, err
		}
		out[cn] = ts
	}
	return out, rows.Err()
}
