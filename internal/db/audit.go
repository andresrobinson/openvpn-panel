package db

import (
	"fmt"
	"strings"
	"time"
)

// ensureColumn adds a column to an existing table when an older database lacks it.
func (s *Store) ensureColumn(table, column, decl string) error {
	rows, err := s.DB.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	rows.Close()
	if found {
		return nil
	}
	_, err = s.DB.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, decl))
	return err
}

type AuditEntry struct {
	ID     int    `json:"id"`
	TS     string `json:"ts"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Target string `json:"target"`
	IP     string `json:"ip"`
	Result string `json:"result"`
}

// Audit records a security-relevant event. Never pass secrets in target.
func (s *Store) Audit(actor, action, target, ip, result string) {
	actor, target = clip(actor), clip(target)
	s.DB.Exec(`INSERT INTO audit_log (actor, action, target, ip, result) VALUES (?, ?, ?, ?, ?)`,
		actor, action, target, ip, result)
}

func (s *Store) AuditList(limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.DB.Query(`SELECT id, ts, COALESCE(actor,''), action, COALESCE(target,''), COALESCE(ip,''), result
		FROM audit_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.TS, &e.Actor, &e.Action, &e.Target, &e.IP, &e.Result); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// TokenRevoke blocks a token id until it would have expired anyway.
func (s *Store) TokenRevoke(jti string, expires time.Time) error {
	s.DB.Exec(`DELETE FROM revoked_tokens WHERE expires_at < ?`, time.Now().Unix())
	_, err := s.DB.Exec(`INSERT OR REPLACE INTO revoked_tokens (jti, expires_at) VALUES (?, ?)`, jti, expires.Unix())
	return err
}

func (s *Store) TokenIsRevoked(jti string) bool {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM revoked_tokens WHERE jti = ?`, jti).Scan(&n)
	return err != nil || n > 0 // fail closed
}

func (s *Store) AdminExists(id int) bool {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM admin_users WHERE id = ?`, id).Scan(&n)
	return err == nil && n > 0
}

// AdminTotp helpers: the secret is only active once the person proved they can generate a code.
func (s *Store) AdminSetTotpPending(id int, secret string) error {
	_, err := s.DB.Exec(`UPDATE admin_users SET totp_pending = ? WHERE id = ?`, secret, id)
	return err
}

func (s *Store) AdminTotpPending(id int) (string, error) {
	var v *string
	if err := s.DB.QueryRow(`SELECT totp_pending FROM admin_users WHERE id = ?`, id).Scan(&v); err != nil {
		return "", err
	}
	if v == nil {
		return "", nil
	}
	return *v, nil
}

func (s *Store) AdminEnableTotp(id int, secret string) error {
	_, err := s.DB.Exec(`UPDATE admin_users SET totp_secret = ?, totp_pending = NULL WHERE id = ?`, secret, id)
	return err
}

func (s *Store) AdminDisableTotp(id int) error {
	_, err := s.DB.Exec(`UPDATE admin_users SET totp_secret = NULL, totp_pending = NULL WHERE id = ?`, id)
	return err
}

func (s *Store) AdminSetPassword(id int, hash string) error {
	_, err := s.DB.Exec(`UPDATE admin_users SET password_hash = ? WHERE id = ?`, hash, id)
	return err
}

// AdminTotpCoverage returns how many admins exist and how many have TOTP enabled.
func (s *Store) AdminTotpCoverage() (total, enrolled int, err error) {
	err = s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(CASE WHEN totp_secret IS NOT NULL AND totp_secret != '' THEN 1 ELSE 0 END), 0) FROM admin_users`).Scan(&total, &enrolled)
	return
}

// clip bounds attacker-supplied text (for example a login name) before it is stored.
func clip(s string) string {
	const max = 128
	if len(s) > max {
		return s[:max]
	}
	return s
}

// AuditFilter narrows the audit log. Empty fields are ignored.
type AuditFilter struct {
	Actor, Action, Result, Text string
	From, To                    string // "2006-01-02" (UTC), inclusive
	Limit                       int
}

// AuditQuery returns newest-first entries matching the filter. All values are bound
// parameters, never concatenated into SQL.
func (s *Store) AuditQuery(f AuditFilter) ([]AuditEntry, error) {
	q := `SELECT id, ts, COALESCE(actor,''), action, COALESCE(target,''), COALESCE(ip,''), result FROM audit_log WHERE 1=1`
	var args []any
	if f.Actor != "" {
		q += ` AND actor = ?`
		args = append(args, f.Actor)
	}
	if f.Action != "" {
		q += ` AND action = ?`
		args = append(args, f.Action)
	}
	if f.Result != "" {
		q += ` AND result = ?`
		args = append(args, f.Result)
	}
	if f.Text != "" {
		q += ` AND (target LIKE ? ESCAPE '\' OR actor LIKE ? ESCAPE '\' OR ip LIKE ? ESCAPE '\')`
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Text) + "%"
		args = append(args, like, like, like)
	}
	if f.From != "" {
		q += ` AND ts >= ?`
		args = append(args, f.From+" 00:00:00")
	}
	if f.To != "" {
		q += ` AND ts <= ?`
		args = append(args, f.To+" 23:59:59")
	}
	limit := f.Limit
	if limit <= 0 || limit > 10000 {
		limit = 500
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.TS, &e.Actor, &e.Action, &e.Target, &e.IP, &e.Result); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AuditActions lists the distinct action names, for the filter drop-down.
func (s *Store) AuditActions() ([]string, error) {
	rows, err := s.DB.Query(`SELECT DISTINCT action FROM audit_log ORDER BY action`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
