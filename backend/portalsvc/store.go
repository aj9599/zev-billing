package portalsvc

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Roles in the portal.
const (
	RoleInstaller = "installer" // sees and manages every device and all people
	RoleOwner     = "owner"     // sees the devices they own or were given
)

// Account is a person in the portal. FirebaseUID is empty while an invitation
// has not been used yet.
type Account struct {
	ID          int64     `json:"id"`
	FirebaseUID string    `json:"-"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	Role        string    `json:"role"`
	Disabled    bool      `json:"disabled"`
	CreatedAt   time.Time `json:"created_at"`
	LastSeen    time.Time `json:"last_seen"`
	Pending     bool      `json:"pending"`
	DeviceIDs   []string  `json:"device_ids"`
}

// Device is a paired ZEV Billing Pi.
type Device struct {
	ID          string
	Name        string
	Slug        string
	InstallID   string
	Secret      string
	OwnerID     sql.NullInt64
	TunnelID    string
	DNSRecordID string
	TunnelToken string
	CreatedAt   time.Time
	LastSeen    time.Time
	Status      json.RawMessage
	Version     string
}

// Pairing is an open pairing code.
type Pairing struct {
	Code      string
	PollToken string
	Info      json.RawMessage
	ExpiresAt time.Time
	DeviceID  string
	CreatedIP string
}

// Store wraps the portal's own SQLite database.
type Store struct{ db *sql.DB }

// OpenStore opens (and creates) the portal database.
func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite3", path+"?_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	return s, s.migrate()
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS accounts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			firebase_uid TEXT UNIQUE,
			email TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL DEFAULT 'owner',
			disabled INTEGER NOT NULL DEFAULT 0,
			invited_by INTEGER,
			created_at INTEGER NOT NULL,
			last_seen INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS devices (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			install_id TEXT NOT NULL DEFAULT '',
			secret TEXT NOT NULL,
			owner_id INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
			tunnel_id TEXT NOT NULL DEFAULT '',
			dns_record_id TEXT NOT NULL DEFAULT '',
			tunnel_token TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			last_seen INTEGER NOT NULL DEFAULT 0,
			status_json TEXT NOT NULL DEFAULT '{}',
			version TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_devices_install ON devices(install_id)`,
		`CREATE TABLE IF NOT EXISTS device_access (
			account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
			device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
			PRIMARY KEY (account_id, device_id)
		)`,
		`CREATE TABLE IF NOT EXISTS pairings (
			code TEXT PRIMARY KEY,
			poll_token TEXT NOT NULL UNIQUE,
			info_json TEXT NOT NULL,
			expires_at INTEGER NOT NULL,
			device_id TEXT NOT NULL DEFAULT '',
			created_ip TEXT NOT NULL DEFAULT ''
		)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func unix(t int64) time.Time {
	if t == 0 {
		return time.Time{}
	}
	return time.Unix(t, 0)
}

// ---------------------------------------------------------------------------
// Accounts
// ---------------------------------------------------------------------------

const accountCols = `id, COALESCE(firebase_uid,''), email, name, role, disabled, created_at, last_seen`

func scanAccount(row interface{ Scan(...interface{}) error }) (*Account, error) {
	var a Account
	var disabled int
	var created, seen int64
	if err := row.Scan(&a.ID, &a.FirebaseUID, &a.Email, &a.Name, &a.Role, &disabled, &created, &seen); err != nil {
		return nil, err
	}
	a.Disabled = disabled == 1
	a.CreatedAt, a.LastSeen = unix(created), unix(seen)
	a.Pending = a.FirebaseUID == ""
	return &a, nil
}

// ResolveAccount finds the account for a signed-in Firebase user. It links an
// invitation by e-mail on first sign-in and creates a plain owner account for
// anyone else. installer=true promotes the account (bootstrap list).
func (s *Store) ResolveAccount(uid, email, name string, installer bool) (*Account, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	now := time.Now().Unix()
	a, err := scanAccount(s.db.QueryRow(`SELECT `+accountCols+` FROM accounts WHERE firebase_uid = ?`, uid))
	if errors.Is(err, sql.ErrNoRows) && email != "" {
		a, err = scanAccount(s.db.QueryRow(`SELECT `+accountCols+` FROM accounts WHERE email = ? AND firebase_uid IS NULL`, email))
		if err == nil {
			if _, err := s.db.Exec(`UPDATE accounts SET firebase_uid = ? WHERE id = ?`, uid, a.ID); err != nil {
				return nil, err
			}
			a.FirebaseUID, a.Pending = uid, false
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		role := RoleOwner
		if installer {
			role = RoleInstaller
		}
		res, err := s.db.Exec(`INSERT INTO accounts (firebase_uid, email, name, role, created_at, last_seen) VALUES (?, ?, ?, ?, ?, ?)`,
			uid, email, name, role, now, now)
		if err != nil {
			return nil, err
		}
		id, _ := res.LastInsertId()
		return s.AccountByID(id)
	}
	if err != nil {
		return nil, err
	}
	if installer && a.Role != RoleInstaller {
		a.Role = RoleInstaller
		_, _ = s.db.Exec(`UPDATE accounts SET role = ? WHERE id = ?`, RoleInstaller, a.ID)
	}
	if a.Name == "" && name != "" {
		a.Name = name
		_, _ = s.db.Exec(`UPDATE accounts SET name = ? WHERE id = ?`, name, a.ID)
	}
	if email != "" && a.Email != email {
		// The person changed their e-mail at Google/Firebase; keep ours in step
		// unless another account already uses it.
		if _, err := s.db.Exec(`UPDATE accounts SET email = ? WHERE id = ?`, email, a.ID); err == nil {
			a.Email = email
		}
	}
	_, _ = s.db.Exec(`UPDATE accounts SET last_seen = ? WHERE id = ?`, now, a.ID)
	a.LastSeen = unix(now)
	return a, nil
}

func (s *Store) AccountByID(id int64) (*Account, error) {
	return scanAccount(s.db.QueryRow(`SELECT `+accountCols+` FROM accounts WHERE id = ?`, id))
}

func (s *Store) AccountByEmail(email string) (*Account, error) {
	return scanAccount(s.db.QueryRow(`SELECT `+accountCols+` FROM accounts WHERE email = ?`, strings.ToLower(strings.TrimSpace(email))))
}

// InviteAccount creates a pending account (or returns the existing one).
func (s *Store) InviteAccount(email, name, role string, invitedBy int64) (*Account, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if a, err := s.AccountByEmail(email); err == nil {
		return a, nil
	}
	res, err := s.db.Exec(`INSERT INTO accounts (email, name, role, invited_by, created_at) VALUES (?, ?, ?, ?, ?)`,
		email, name, role, invitedBy, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.AccountByID(id)
}

// ListAccounts returns every account with the devices it was given.
func (s *Store) ListAccounts() ([]*Account, error) {
	rows, err := s.db.Query(`SELECT ` + accountCols + ` FROM accounts ORDER BY role = 'installer' DESC, LOWER(COALESCE(NULLIF(name,''), email))`)
	if err != nil {
		return nil, err
	}
	var out []*Account
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		a.DeviceIDs = []string{}
		out = append(out, a)
	}
	rows.Close()
	byID := map[int64]*Account{}
	for _, a := range out {
		byID[a.ID] = a
	}
	add := func(q string) error {
		r, err := s.db.Query(q)
		if err != nil {
			return err
		}
		defer r.Close()
		for r.Next() {
			var aid int64
			var did string
			if err := r.Scan(&aid, &did); err != nil {
				return err
			}
			if a := byID[aid]; a != nil && !contains(a.DeviceIDs, did) {
				a.DeviceIDs = append(a.DeviceIDs, did)
			}
		}
		return nil
	}
	if err := add(`SELECT owner_id, id FROM devices WHERE owner_id IS NOT NULL`); err != nil {
		return nil, err
	}
	if err := add(`SELECT account_id, device_id FROM device_access`); err != nil {
		return nil, err
	}
	return out, nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// UpdateAccount changes name/role.
func (s *Store) UpdateAccount(id int64, name, role string) error {
	_, err := s.db.Exec(`UPDATE accounts SET name = ?, role = ? WHERE id = ?`, name, role, id)
	return err
}

// SetAccess replaces the extra devices an account may open (ownership stays).
func (s *Store) SetAccess(accountID int64, deviceIDs []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM device_access WHERE account_id = ?`, accountID); err != nil {
		return err
	}
	for _, d := range deviceIDs {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO device_access (account_id, device_id)
			SELECT ?, id FROM devices WHERE id = ? AND COALESCE(owner_id,0) != ?`, accountID, d, accountID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteAccount(id int64) error {
	_, err := s.db.Exec(`DELETE FROM accounts WHERE id = ?`, id)
	return err
}

// ---------------------------------------------------------------------------
// Devices
// ---------------------------------------------------------------------------

const deviceCols = `id, name, slug, install_id, secret, owner_id, tunnel_id, dns_record_id, tunnel_token, created_at, last_seen, status_json, version`

func scanDevice(row interface{ Scan(...interface{}) error }) (*Device, error) {
	var d Device
	var created, seen int64
	var status string
	if err := row.Scan(&d.ID, &d.Name, &d.Slug, &d.InstallID, &d.Secret, &d.OwnerID, &d.TunnelID, &d.DNSRecordID, &d.TunnelToken, &created, &seen, &status, &d.Version); err != nil {
		return nil, err
	}
	d.CreatedAt, d.LastSeen = unix(created), unix(seen)
	d.Status = json.RawMessage(status)
	return &d, nil
}

func (s *Store) DeviceByID(id string) (*Device, error) {
	return scanDevice(s.db.QueryRow(`SELECT `+deviceCols+` FROM devices WHERE id = ?`, id))
}

func (s *Store) DeviceByInstallID(installID string) (*Device, error) {
	if installID == "" {
		return nil, sql.ErrNoRows
	}
	return scanDevice(s.db.QueryRow(`SELECT `+deviceCols+` FROM devices WHERE install_id = ?`, installID))
}

func (s *Store) SlugTaken(slug string) bool {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM devices WHERE slug = ?`, slug).Scan(&n)
	return n > 0
}

// DevicesFor returns the devices an account may see.
func (s *Store) DevicesFor(a *Account) ([]*Device, error) {
	q := `SELECT ` + deviceCols + ` FROM devices`
	var args []interface{}
	if a.Role != RoleInstaller {
		q += ` WHERE owner_id = ? OR id IN (SELECT device_id FROM device_access WHERE account_id = ?)`
		args = append(args, a.ID, a.ID)
	}
	q += ` ORDER BY LOWER(name)`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// CanOpen says whether an account may open a device.
func (s *Store) CanOpen(a *Account, d *Device) bool {
	if a.Disabled {
		return false
	}
	if a.Role == RoleInstaller || (d.OwnerID.Valid && d.OwnerID.Int64 == a.ID) {
		return true
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM device_access WHERE account_id = ? AND device_id = ?`, a.ID, d.ID).Scan(&n)
	return n > 0
}

// CanManage says whether an account may rename/unpair a device.
func CanManage(a *Account, d *Device) bool {
	if a.Disabled {
		return false
	}
	return a.Role == RoleInstaller || (d.OwnerID.Valid && d.OwnerID.Int64 == a.ID)
}

func (s *Store) InsertDevice(d *Device) error {
	_, err := s.db.Exec(`INSERT INTO devices (id, name, slug, install_id, secret, owner_id, tunnel_id, dns_record_id, tunnel_token, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, d.ID, d.Name, d.Slug, d.InstallID, d.Secret, d.OwnerID, d.TunnelID, d.DNSRecordID, d.TunnelToken, time.Now().Unix())
	return err
}

func (s *Store) UpdateDeviceSecret(id, secret string) error {
	_, err := s.db.Exec(`UPDATE devices SET secret = ? WHERE id = ?`, secret, id)
	return err
}

func (s *Store) UpdateDeviceTunnel(id, tunnelID, dnsID, token string) error {
	_, err := s.db.Exec(`UPDATE devices SET tunnel_id = ?, dns_record_id = ?, tunnel_token = ? WHERE id = ?`, tunnelID, dnsID, token, id)
	return err
}

func (s *Store) UpdateDeviceMeta(id, name string, owner sql.NullInt64) error {
	_, err := s.db.Exec(`UPDATE devices SET name = ?, owner_id = ? WHERE id = ?`, name, owner, id)
	if err == nil && owner.Valid {
		_, _ = s.db.Exec(`DELETE FROM device_access WHERE account_id = ? AND device_id = ?`, owner.Int64, id)
	}
	return err
}

func (s *Store) DeleteDevice(id string) error {
	_, err := s.db.Exec(`DELETE FROM devices WHERE id = ?`, id)
	return err
}

func (s *Store) RecordHeartbeat(id, version string, status []byte) error {
	_, err := s.db.Exec(`UPDATE devices SET last_seen = ?, version = ?, status_json = ? WHERE id = ?`, time.Now().Unix(), version, string(status), id)
	return err
}

// AllowedUIDs lists the Firebase uids that may open a device right now.
func (s *Store) AllowedUIDs(d *Device) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT firebase_uid FROM accounts
		WHERE firebase_uid IS NOT NULL AND disabled = 0 AND (
			role = 'installer' OR id = ? OR id IN (SELECT account_id FROM device_access WHERE device_id = ?))`, d.OwnerID, d.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Pairings
// ---------------------------------------------------------------------------

func (s *Store) InsertPairing(p *Pairing) error {
	_, _ = s.db.Exec(`DELETE FROM pairings WHERE expires_at < ?`, time.Now().Add(-time.Hour).Unix())
	_, err := s.db.Exec(`INSERT INTO pairings (code, poll_token, info_json, expires_at, created_ip) VALUES (?, ?, ?, ?, ?)`,
		p.Code, p.PollToken, string(p.Info), p.ExpiresAt.Unix(), p.CreatedIP)
	return err
}

func scanPairing(row interface{ Scan(...interface{}) error }) (*Pairing, error) {
	var p Pairing
	var info string
	var exp int64
	if err := row.Scan(&p.Code, &p.PollToken, &info, &exp, &p.DeviceID); err != nil {
		return nil, err
	}
	p.Info, p.ExpiresAt = json.RawMessage(info), unix(exp)
	return &p, nil
}

func (s *Store) PairingByCode(code string) (*Pairing, error) {
	return scanPairing(s.db.QueryRow(`SELECT code, poll_token, info_json, expires_at, device_id FROM pairings WHERE code = ?`, code))
}

func (s *Store) PairingByPollToken(tok string) (*Pairing, error) {
	return scanPairing(s.db.QueryRow(`SELECT code, poll_token, info_json, expires_at, device_id FROM pairings WHERE poll_token = ?`, tok))
}

func (s *Store) ClaimPairing(code, deviceID string) error {
	res, err := s.db.Exec(`UPDATE pairings SET device_id = ? WHERE code = ? AND device_id = '' AND expires_at > ?`, deviceID, code, time.Now().Unix())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("code already used or expired")
	}
	return nil
}

func (s *Store) DeletePairing(code string) {
	_, _ = s.db.Exec(`DELETE FROM pairings WHERE code = ?`, code)
}

// ReleasePairing undoes ClaimPairing when setting up the device failed.
func (s *Store) ReleasePairing(code string) {
	_, _ = s.db.Exec(`UPDATE pairings SET device_id = '' WHERE code = ?`, code)
}
