package db

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/cptn73m0/openvpn-panel/internal/model"
)

var ErrNotFound = errors.New("not found")

func scanAdmin(rows interface{ Scan(...any) error }) (model.AdminUser, error) {
	var u model.AdminUser
	var totp sql.NullString
	err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &totp, &u.Role, &u.CreatedAt)
	if totp.Valid {
		u.TotpSecret = totp.String
	}
	return u, err
}

func (s *Store) AdminGetByUsername(username string) (model.AdminUser, error) {
	row := s.DB.QueryRow(
		`SELECT id, username, password_hash, totp_secret, role, created_at FROM admin_users WHERE username = ?`,
		username)
	u, err := scanAdmin(row)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) AdminGet(id int) (model.AdminUser, error) {
	row := s.DB.QueryRow(
		`SELECT id, username, password_hash, totp_secret, role, created_at FROM admin_users WHERE id = ?`, id)
	u, err := scanAdmin(row)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) AdminList() ([]model.AdminUser, error) {
	rows, err := s.DB.Query(
		`SELECT id, username, password_hash, totp_secret, role, created_at FROM admin_users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.AdminUser
	for rows.Next() {
		u, err := scanAdmin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) AdminCreate(username, passwordHash string) (int, error) {
	res, err := s.DB.Exec(
		`INSERT INTO admin_users (username, password_hash) VALUES (?, ?)`, username, passwordHash)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	return int(id), err
}

func (s *Store) AdminDelete(id int) error {
	_, err := s.DB.Exec(`DELETE FROM admin_users WHERE id = ?`, id)
	return err
}

func scanVpnUser(rows interface{ Scan(...any) error }) (model.VpnUser, error) {
	var u model.VpnUser
	var enabled int
	var passwordHash sql.NullString
	var username sql.NullString
	var email sql.NullString
	var expiresAt sql.NullString
	var notes sql.NullString

	err := rows.Scan(&u.ID, &u.CommonName, &username, &passwordHash, &email, &enabled,
		&u.CreatedAt, &expiresAt, &notes)
	u.Enabled = enabled == 1
	if username.Valid {
		u.Username = username.String
	}
	if email.Valid {
		u.Email = email.String
	}
	if expiresAt.Valid {
		u.ExpiresAt = expiresAt.String
	}
	if notes.Valid {
		u.Notes = notes.String
	}
	return u, err
}

func (s *Store) VpnUserGet(id int) (model.VpnUser, error) {
	row := s.DB.QueryRow(
		`SELECT id, common_name, username, password_hash, email, enabled, created_at, expires_at, notes
		 FROM vpn_users WHERE id = ?`, id)
	u, err := scanVpnUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) VpnUserGetByCommonName(cn string) (model.VpnUser, error) {
	row := s.DB.QueryRow(
		`SELECT id, common_name, username, password_hash, email, enabled, created_at, expires_at, notes
		 FROM vpn_users WHERE common_name = ?`, cn)
	u, err := scanVpnUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) VpnUserList() ([]model.VpnUser, error) {
	rows, err := s.DB.Query(
		`SELECT id, common_name, username, password_hash, email, enabled, created_at, expires_at, notes
		 FROM vpn_users ORDER BY common_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.VpnUser
	for rows.Next() {
		u, err := scanVpnUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) VpnUserCreate(cn string, passwordHash sql.NullString) (int, error) {
	var ph any
	if passwordHash.Valid {
		ph = passwordHash.String
	}
	res, err := s.DB.Exec(
		`INSERT INTO vpn_users (common_name, password_hash, enabled) VALUES (?, ?, 1)`, cn, ph)
	if err != nil {
		return 0, fmt.Errorf("insert vpn user: %w", err)
	}
	id, err := res.LastInsertId()
	return int(id), err
}

func (s *Store) VpnUserUpdate(id int, fields map[string]any) error {
	cols := ""
	args := []any{}
	for k, v := range fields {
		if cols != "" {
			cols += ", "
		}
		cols += k + " = ?"
		args = append(args, v)
	}
	args = append(args, id)
	q := fmt.Sprintf("UPDATE vpn_users SET %s WHERE id = ?", cols)
	_, err := s.DB.Exec(q, args...)
	return err
}

func (s *Store) VpnUserSetEnabled(id int, enabled bool) error {
	_, err := s.DB.Exec(`UPDATE vpn_users SET enabled = ? WHERE id = ?`, enabled, id)
	return err
}

func (s *Store) VpnUserDelete(id int) error {
	_, err := s.DB.Exec(`DELETE FROM vpn_users WHERE id = ?`, id)
	return err
}

func (s *Store) VpnUserPasswordHash(id int) (string, error) {
	var ph string
	err := s.DB.QueryRow(`SELECT password_hash FROM vpn_users WHERE id = ?`, id).Scan(&ph)
	if err != nil {
		return "", err
	}
	return ph, nil
}

func (s *Store) VpnUserSetPassword(id int, hash string) error {
	_, err := s.DB.Exec(`UPDATE vpn_users SET password_hash = ? WHERE id = ?`, hash, id)
	return err
}