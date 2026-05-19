package db

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type Shabad struct {
	ID       int64   `json:"id"`
	Title    string  `json:"title"`
	Raag     string  `json:"raag,omitempty"`
	Writer   string  `json:"writer,omitempty"`
	Duration float64 `json:"duration"`
	Filename string  `json:"filename,omitempty"`
	Created  string  `json:"created"`
}

type FingerprintHash struct {
	ID        int64 `json:"id"`
	ShabadID  int64 `json:"shabad_id"`
	HashValue uint32 `json:"hash"`
	Offset    int   `json:"offset"`
}

type DB struct {
	db *sql.DB
}

func Open(path string) (*DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}

	return &DB{db: db}, nil
}

func (d *DB) Close() error {
	return d.db.Close()
}

func (d *DB) CreateTables() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS shabads (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			raag TEXT DEFAULT '',
			writer TEXT DEFAULT '',
			duration REAL DEFAULT 0,
			filename TEXT DEFAULT '',
			created TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS fingerprints (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			shabad_id INTEGER NOT NULL,
			hash INTEGER NOT NULL,
			offset INTEGER NOT NULL,
			FOREIGN KEY (shabad_id) REFERENCES shabads(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_fingerprints_hash ON fingerprints(hash)`,
		`CREATE INDEX IF NOT EXISTS idx_fingerprints_shabad_id ON fingerprints(shabad_id)`,
	}

	for _, q := range queries {
		if _, err := d.db.Exec(q); err != nil {
			return fmt.Errorf("create table: %w", err)
		}
	}
	return nil
}

func (d *DB) AddShabad(title, raag, writer string, duration float64, filename string) (int64, error) {
	result, err := d.db.Exec(
		`INSERT INTO shabads (title, raag, writer, duration, filename, created) VALUES (?, ?, ?, ?, ?, ?)`,
		title, raag, writer, duration, filename, time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return 0, fmt.Errorf("insert shabad: %w", err)
	}
	return result.LastInsertId()
}

func (d *DB) GetShabad(id int64) (*Shabad, error) {
	row := d.db.QueryRow(`SELECT id, title, raag, writer, duration, filename, created FROM shabads WHERE id = ?`, id)
	var s Shabad
	err := row.Scan(&s.ID, &s.Title, &s.Raag, &s.Writer, &s.Duration, &s.Filename, &s.Created)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("shabad not found: %d", id)
	}
	if err != nil {
		return nil, fmt.Errorf("scan shabad: %w", err)
	}
	return &s, nil
}

func (d *DB) ListShabads() ([]Shabad, error) {
	rows, err := d.db.Query(`SELECT id, title, raag, writer, duration, filename, created FROM shabads ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list shabads: %w", err)
	}
	defer rows.Close()

	var shabads []Shabad
	for rows.Next() {
		var s Shabad
		if err := rows.Scan(&s.ID, &s.Title, &s.Raag, &s.Writer, &s.Duration, &s.Filename, &s.Created); err != nil {
			return nil, fmt.Errorf("scan shabad: %w", err)
		}
		shabads = append(shabads, s)
	}
	return shabads, rows.Err()
}

func (d *DB) DeleteShabad(id int64) error {
	_, err := d.db.Exec(`DELETE FROM fingerprints WHERE shabad_id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete fingerprints: %w", err)
	}
	_, err = d.db.Exec(`DELETE FROM shabads WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete shabad: %w", err)
	}
	return nil
}

func (d *DB) InsertFingerprints(shabadID int64, hashes []HashEntry) error {
	tx, err := d.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO fingerprints (shabad_id, hash, offset) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare stmt: %w", err)
	}
	defer stmt.Close()

	for _, h := range hashes {
		if _, err := stmt.Exec(shabadID, h.Hash, h.Offset); err != nil {
			return fmt.Errorf("insert fingerprint: %w", err)
		}
	}

	return tx.Commit()
}

func (d *DB) GetFingerprintsByHash(hashes []uint32) ([]FingerprintHash, error) {
	if len(hashes) == 0 {
		return nil, nil
	}

	query := `SELECT id, shabad_id, hash, offset FROM fingerprints WHERE hash IN (`
	args := make([]interface{}, len(hashes))
	for i, h := range hashes {
		if i > 0 {
			query += ", "
		}
		query += "?"
		args[i] = h
	}
	query += `)`

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("get fingerprints: %w", err)
	}
	defer rows.Close()

	var results []FingerprintHash
	for rows.Next() {
		var f FingerprintHash
		if err := rows.Scan(&f.ID, &f.ShabadID, &f.HashValue, &f.Offset); err != nil {
			return nil, fmt.Errorf("scan fingerprint: %w", err)
		}
		results = append(results, f)
	}
	return results, rows.Err()
}

func (d *DB) GetFingerprintCount(shabadID int64) (int, error) {
	var count int
	err := d.db.QueryRow(`SELECT COUNT(*) FROM fingerprints WHERE shabad_id = ?`, shabadID).Scan(&count)
	return count, err
}

func (d *DB) GetTotalFingerprints() (int, error) {
	var count int
	err := d.db.QueryRow(`SELECT COUNT(*) FROM fingerprints`).Scan(&count)
	return count, err
}

type HashEntry struct {
	Hash   uint32
	Offset int
}
