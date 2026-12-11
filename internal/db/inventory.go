package db

import (
	"time"
)

// InventoryEntry is a certificate learned from an external PKI (read-only inventory).
type InventoryEntry struct {
	SerialHex   string
	CommonName  string
	Status      string // valid | revoked | expired
	Type        string // client | server
	IssuedAt    time.Time
	ExpiresAt   time.Time
	Fingerprint string
}

// InventorySync mirrors an external PKI into the panel's tables. It only writes to the
// panel's own database. Client CNs become VPN user records; server certs have no user.
// It returns how many certificates were added and updated.
func (s *Store) InventorySync(entries []InventoryEntry) (added, updated int, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	const tf = "2006-01-02 15:04:05"
	for _, e := range entries {
		var existing int
		qerr := tx.QueryRow(`SELECT id FROM certificates WHERE serial_hex = ?`, e.SerialHex).Scan(&existing)
		if qerr == nil {
			if _, err := tx.Exec(`UPDATE certificates SET status = ?, expires_at = ?,
				fingerprint_sha256 = CASE WHEN ? != '' THEN ? ELSE fingerprint_sha256 END WHERE id = ?`,
				e.Status, e.ExpiresAt.UTC().Format(tf), e.Fingerprint, e.Fingerprint, existing); err != nil {
				return 0, 0, err
			}
			updated++
			continue
		}

		var userID any
		if e.Type != "server" {
			var id int64
			if err := tx.QueryRow(`SELECT id FROM vpn_users WHERE common_name = ?`, e.CommonName).Scan(&id); err != nil {
				res, err := tx.Exec(`INSERT INTO vpn_users (common_name, enabled, notes) VALUES (?, 1, 'imported from PKI inventory')`, e.CommonName)
				if err != nil {
					return 0, 0, err
				}
				id, _ = res.LastInsertId()
			}
			userID = id
		}
		issued := e.IssuedAt
		if issued.IsZero() {
			issued = time.Now()
		}
		if _, err := tx.Exec(`INSERT INTO certificates (user_id, serial_hex, type, status, issued_at, expires_at, fingerprint_sha256)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, userID, e.SerialHex, e.Type, e.Status,
			issued.UTC().Format(tf), e.ExpiresAt.UTC().Format(tf), e.Fingerprint); err != nil {
			return 0, 0, err
		}
		added++
	}
	return added, updated, tx.Commit()
}
