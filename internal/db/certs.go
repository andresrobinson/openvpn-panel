package db

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/cptn73m0/openvpn-panel/internal/model"
)

func scanCert(rows interface{ Scan(...any) error }) (model.Certificate, error) {
	var c model.Certificate
	var userID sql.NullInt64
	var fp sql.NullString
	err := rows.Scan(&c.ID, &userID, &c.SerialHex, &c.Type, &c.Status, &c.IssuedAt,
		&c.ExpiresAt, &fp)
	c.UserID = int(userID.Int64)
	c.FingerprintSHA256 = fp.String
	return c, err
}

func (s *Store) CertGet(id int) (model.Certificate, error) {
	row := s.DB.QueryRow(
		`SELECT id, user_id, serial_hex, type, status, issued_at, expires_at, fingerprint_sha256
		 FROM certificates WHERE id = ?`, id)
	c, err := scanCert(row)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (s *Store) CertList() ([]model.Certificate, error) {
	rows, err := s.DB.Query(
		`SELECT id, user_id, serial_hex, type, status, issued_at, expires_at, fingerprint_sha256
		 FROM certificates ORDER BY issued_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Certificate
	for rows.Next() {
		c, err := scanCert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CertListByUser(userID int) ([]model.Certificate, error) {
	rows, err := s.DB.Query(
		`SELECT id, user_id, serial_hex, type, status, issued_at, expires_at, fingerprint_sha256
		 FROM certificates WHERE user_id = ? ORDER BY issued_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Certificate
	for rows.Next() {
		c, err := scanCert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CertCreate(userID int, serialHex, certType, expiresAt, fingerprint string) (int, error) {
	res, err := s.DB.Exec(
		`INSERT INTO certificates (user_id, serial_hex, type, status, expires_at, fingerprint_sha256)
		 VALUES (?, ?, ?, 'valid', ?, ?)`, userID, serialHex, certType, expiresAt, fingerprint)
	if err != nil {
		return 0, fmt.Errorf("insert cert: %w", err)
	}
	id, err := res.LastInsertId()
	return int(id), err
}

func (s *Store) CertRevoke(id int) error {
	_, err := s.DB.Exec(`UPDATE certificates SET status = 'revoked' WHERE id = ?`, id)
	return err
}

func (s *Store) CertRevokeAllForUser(userID int) error {
	_, err := s.DB.Exec(`UPDATE certificates SET status = 'revoked' WHERE user_id = ?`, userID)
	return err
}

func (s *Store) CertRevokeBySerial(serialHex string) error {
	_, err := s.DB.Exec(`UPDATE certificates SET status = 'revoked' WHERE serial_hex = ?`, serialHex)
	return err
}

func (s *Store) CertFingerprint(certID int) (string, error) {
	var fp string
	err := s.DB.QueryRow(`SELECT fingerprint_sha256 FROM certificates WHERE id = ?`, certID).Scan(&fp)
	return fp, err
}