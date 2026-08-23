// Package store 提供 SQLite 持久化：建表迁移与各实体读写。
package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// DB 是持久化句柄。
type DB struct {
	Handle *sql.DB
}

// Open 打开（或创建）SQLite 数据库并执行幂等迁移。
func Open(path string) (*DB, error) {
	dsn := path
	if dsn == "" {
		dsn = ":memory:"
	}
	h, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	h.SetMaxOpenConns(1) // 串行化写，避免 SQLITE_BUSY
	if _, err := h.Exec("PRAGMA journal_mode=WAL;"); err != nil {
		return nil, fmt.Errorf("enable WAL: %w", err)
	}
	if _, err := h.Exec("PRAGMA foreign_keys=ON;"); err != nil {
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}
	d := &DB{Handle: h}
	if err := d.migrate(); err != nil {
		_ = h.Close()
		return nil, err
	}
	return d, nil
}

// Close 关闭数据库。
func (d *DB) Close() error {
	if d.Handle == nil {
		return nil
	}
	return d.Handle.Close()
}

// migrate 执行幂等建表。
func (d *DB) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'receiving',
			file_count INTEGER NOT NULL DEFAULT 0,
			edge_count INTEGER NOT NULL DEFAULT 0,
			gen_count INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			finalized_at TEXT,
			archived_at TEXT
		);`,
		`CREATE INDEX IF NOT EXISTS idx_snapshots_status ON snapshots(status);`,
		`CREATE TABLE IF NOT EXISTS snapshot_files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			snapshot_id INTEGER NOT NULL,
			path TEXT NOT NULL,
			kind TEXT NOT NULL DEFAULT 'source',
			digest TEXT NOT NULL,
			size INTEGER NOT NULL DEFAULT 0,
			state TEXT NOT NULL DEFAULT 'unchanged',
			imports_json TEXT NOT NULL DEFAULT '[]',
			UNIQUE(snapshot_id, path)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_files_snapshot ON snapshot_files(snapshot_id);`,
		`CREATE TABLE IF NOT EXISTS dep_edges (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			snapshot_id INTEGER NOT NULL,
			from_path TEXT NOT NULL,
			to_path TEXT NOT NULL,
			kind TEXT NOT NULL DEFAULT 'declared',
			state TEXT NOT NULL DEFAULT 'active',
			reason TEXT NOT NULL DEFAULT '',
			UNIQUE(snapshot_id, from_path, to_path)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_edges_snapshot ON dep_edges(snapshot_id);`,
		`CREATE TABLE IF NOT EXISTS gen_mappings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			snapshot_id INTEGER NOT NULL,
			output_path TEXT NOT NULL,
			generator_path TEXT NOT NULL,
			declared INTEGER NOT NULL DEFAULT 1,
			UNIQUE(snapshot_id, output_path)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_genmappings_snapshot ON gen_mappings(snapshot_id);`,
		`CREATE TABLE IF NOT EXISTS diagnoses (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			base_snapshot_id INTEGER NOT NULL,
			head_snapshot_id INTEGER NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			changed_count INTEGER NOT NULL DEFAULT 0,
			invalidated INTEGER NOT NULL DEFAULT 0,
			missing_gen_count INTEGER NOT NULL DEFAULT 0,
			first_gap_output TEXT NOT NULL DEFAULT '',
			first_gap_gen TEXT NOT NULL DEFAULT '',
			explanation TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			closed_at TEXT,
			UNIQUE(base_snapshot_id, head_snapshot_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_diag_status ON diagnoses(status);`,
		`CREATE TABLE IF NOT EXISTS invalidation_paths (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			diagnosis_id INTEGER NOT NULL,
			path TEXT NOT NULL,
			kind TEXT NOT NULL,
			hop INTEGER NOT NULL DEFAULT 0,
			via TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS idx_invpaths_diag ON invalidation_paths(diagnosis_id);`,
		`CREATE TABLE IF NOT EXISTS rules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			generator_pattern TEXT NOT NULL,
			output_pattern TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'draft',
			version INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			published_at TEXT
		);`,
		`CREATE TABLE IF NOT EXISTS rule_versions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			rule_id INTEGER NOT NULL,
			version INTEGER NOT NULL,
			content TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_ruleversions_rule ON rule_versions(rule_id);`,
	}
	for _, s := range stmts {
		if _, err := d.Handle.Exec(s); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}
