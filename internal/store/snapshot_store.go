package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"task205-incrdiag/internal/model"
)

// SnapshotStore 负责快照、文件、依赖边与生成映射的持久化。
type SnapshotStore struct {
	db *sql.DB
}

// NewSnapshotStore 构造 SnapshotStore。
func NewSnapshotStore(db *sql.DB) *SnapshotStore { return &SnapshotStore{db: db} }

const timeLayout = "2006-01-02T15:04:05.999999999Z07:00"

func now() string { return time.Now().UTC().Format(timeLayout) }

func parseTime(s string) time.Time {
	t, _ := time.Parse(timeLayout, s)
	return t
}

func nullableTime(s sql.NullString) *time.Time {
	if !s.Valid || s.String == "" {
		return nil
	}
	t := parseTime(s.String)
	return &t
}

// CreateSnapshot 创建接收中的快照。
func (s *SnapshotStore) CreateSnapshot(name string) (*model.Snapshot, error) {
	res, err := s.db.Exec(
		`INSERT INTO snapshots (name, status, created_at) VALUES (?, 'receiving', ?)`,
		name, now())
	if err != nil {
		return nil, fmt.Errorf("create snapshot: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.GetSnapshot(id)
}

// GetSnapshot 按 ID 读取快照。
func (s *SnapshotStore) GetSnapshot(id int64) (*model.Snapshot, error) {
	row := s.db.QueryRow(`SELECT id, name, status, file_count, edge_count, gen_count,
		created_at, finalized_at, archived_at FROM snapshots WHERE id = ?`, id)
	var (
		snap      model.Snapshot
		created   string
		finalized sql.NullString
		archived  sql.NullString
	)
	if err := row.Scan(&snap.ID, &snap.Name, &snap.Status, &snap.FileCount,
		&snap.EdgeCount, &snap.GenCount, &created, &finalized, &archived); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("get snapshot: %w", err)
	}
	snap.CreatedAt = parseTime(created)
	snap.FinalizedAt = nullableTime(finalized)
	snap.ArchivedAt = nullableTime(archived)
	return &snap, nil
}

// ListSnapshots 列出全部快照（按 ID 倒序）。
func (s *SnapshotStore) ListSnapshots() ([]*model.Snapshot, error) {
	rows, err := s.db.Query(`SELECT id, name, status, file_count, edge_count, gen_count,
		created_at, finalized_at, archived_at FROM snapshots ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list snapshots: %w", err)
	}
	defer rows.Close()
	var out []*model.Snapshot
	for rows.Next() {
		var (
			snap      model.Snapshot
			created   string
			finalized sql.NullString
			archived  sql.NullString
		)
		if err := rows.Scan(&snap.ID, &snap.Name, &snap.Status, &snap.FileCount,
			&snap.EdgeCount, &snap.GenCount, &created, &finalized, &archived); err != nil {
			return nil, fmt.Errorf("scan snapshot: %w", err)
		}
		snap.CreatedAt = parseTime(created)
		snap.FinalizedAt = nullableTime(finalized)
		snap.ArchivedAt = nullableTime(archived)
		out = append(out, &snap)
	}
	return out, rows.Err()
}

// UpdateSnapshotStatus 更新快照状态与时间戳，并同步计数。
func (s *SnapshotStore) UpdateSnapshotStatus(id int64, status model.SnapshotStatus, finalizedAt, archivedAt *time.Time) error {
	var f, a interface{}
	if finalizedAt != nil {
		f = finalizedAt.UTC().Format(timeLayout)
	}
	if archivedAt != nil {
		a = archivedAt.UTC().Format(timeLayout)
	}
	_, err := s.db.Exec(
		`UPDATE snapshots SET status = ?, finalized_at = COALESCE(?, finalized_at),
		 archived_at = COALESCE(?, archived_at) WHERE id = ?`,
		status, f, a, id)
	if err != nil {
		return fmt.Errorf("update snapshot status: %w", err)
	}
	return nil
}

// UpdateSnapshotCounts 重新统计快照的文件/边/生成映射数量。
func (s *SnapshotStore) UpdateSnapshotCounts(id int64) error {
	if _, err := s.db.Exec(
		`UPDATE snapshots SET file_count = (SELECT COUNT(*) FROM snapshot_files WHERE snapshot_id = ?),
		 edge_count = (SELECT COUNT(*) FROM dep_edges WHERE snapshot_id = ?),
		 gen_count = (SELECT COUNT(*) FROM gen_mappings WHERE snapshot_id = ?)
		 WHERE id = ?`, id, id, id, id); err != nil {
		return fmt.Errorf("update snapshot counts: %w", err)
	}
	return nil
}

// AddFile 向快照添加文件节点；摘要格式非法返回 ErrInvalidInput。
func (s *SnapshotStore) AddFile(snapshotID int64, f *model.FileEntry) error {
	if err := f.Validate(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidInput, err)
	}
	imports, err := json.Marshal(f.Imports)
	if err != nil {
		return fmt.Errorf("marshal imports: %w", err)
	}
	_, err = s.db.Exec(
		`INSERT INTO snapshot_files (snapshot_id, path, kind, digest, size, state, imports_json)
		 VALUES (?, ?, ?, ?, ?, 'unchanged', ?)`,
		snapshotID, f.Path, f.Kind, f.Digest, f.Size, string(imports))
	if err != nil {
		return fmt.Errorf("add file: %w", err)
	}
	return nil
}

// ListFiles 列出快照内全部文件。
func (s *SnapshotStore) ListFiles(snapshotID int64) ([]*model.FileEntry, error) {
	rows, err := s.db.Query(`SELECT id, snapshot_id, path, kind, digest, size, state, imports_json
		FROM snapshot_files WHERE snapshot_id = ? ORDER BY path`, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	defer rows.Close()
	var out []*model.FileEntry
	for rows.Next() {
		var (
			f       model.FileEntry
			imports string
		)
		if err := rows.Scan(&f.ID, &f.SnapshotID, &f.Path, &f.Kind, &f.Digest, &f.Size, &f.State, &imports); err != nil {
			return nil, fmt.Errorf("scan file: %w", err)
		}
		_ = json.Unmarshal([]byte(imports), &f.Imports)
		out = append(out, &f)
	}
	return out, rows.Err()
}

// GetFile 按快照与路径取文件。
func (s *SnapshotStore) GetFile(snapshotID int64, path string) (*model.FileEntry, error) {
	row := s.db.QueryRow(`SELECT id, snapshot_id, path, kind, digest, size, state, imports_json
		FROM snapshot_files WHERE snapshot_id = ? AND path = ?`, snapshotID, path)
	var (
		f       model.FileEntry
		imports string
	)
	if err := row.Scan(&f.ID, &f.SnapshotID, &f.Path, &f.Kind, &f.Digest, &f.Size, &f.State, &imports); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("get file: %w", err)
	}
	_ = json.Unmarshal([]byte(imports), &f.Imports)
	return &f, nil
}

// AddEdge 登记依赖边（From 依赖 To）；同快照同对边已存在则更新为指定状态。
func (s *SnapshotStore) AddEdge(snapshotID int64, e *model.DepEdge) error {
	if err := e.Validate(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidInput, err)
	}
	_, err := s.db.Exec(
		`INSERT INTO dep_edges (snapshot_id, from_path, to_path, kind, state, reason)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(snapshot_id, from_path, to_path)
		 DO UPDATE SET kind = excluded.kind, state = excluded.state, reason = excluded.reason`,
		snapshotID, e.From, e.To, e.Kind, e.State, e.Reason)
	if err != nil {
		return fmt.Errorf("add edge: %w", err)
	}
	return nil
}

// ListEdges 列出快照内全部依赖边。
func (s *SnapshotStore) ListEdges(snapshotID int64) ([]*model.DepEdge, error) {
	rows, err := s.db.Query(`SELECT id, snapshot_id, from_path, to_path, kind, state, reason
		FROM dep_edges WHERE snapshot_id = ? ORDER BY from_path, to_path`, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("list edges: %w", err)
	}
	defer rows.Close()
	var out []*model.DepEdge
	for rows.Next() {
		var e model.DepEdge
		if err := rows.Scan(&e.ID, &e.SnapshotID, &e.From, &e.To, &e.Kind, &e.State, &e.Reason); err != nil {
			return nil, fmt.Errorf("scan edge: %w", err)
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

// ListEdgesByTo 列出指向指定文件的所有边（供反向传播用）。
func (s *SnapshotStore) ListEdgesByTo(snapshotID int64, to string) ([]*model.DepEdge, error) {
	rows, err := s.db.Query(`SELECT id, snapshot_id, from_path, to_path, kind, state, reason
		FROM dep_edges WHERE snapshot_id = ? AND to_path = ? AND state != 'invalidated'`,
		snapshotID, to)
	if err != nil {
		return nil, fmt.Errorf("list edges by to: %w", err)
	}
	defer rows.Close()
	var out []*model.DepEdge
	for rows.Next() {
		var e model.DepEdge
		if err := rows.Scan(&e.ID, &e.SnapshotID, &e.From, &e.To, &e.Kind, &e.State, &e.Reason); err != nil {
			return nil, fmt.Errorf("scan edge by to: %w", err)
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

// AddGenMapping 登记生成文件映射；同快照同输出已存在则更新生成器与声明标记。
// UPSERT 中的 declared 同步更新，支持已发布规则把"未声明映射"升级为"声明映射"。
func (s *SnapshotStore) AddGenMapping(snapshotID int64, m *model.GenMapping) error {
	if err := m.Validate(); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalidInput, err)
	}
	_, err := s.db.Exec(
		`INSERT INTO gen_mappings (snapshot_id, output_path, generator_path, declared)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(snapshot_id, output_path)
		DO UPDATE SET generator_path = excluded.generator_path, declared = excluded.declared`,
		snapshotID, m.Output, m.Generator, m.Declared)
	if err != nil {
		return fmt.Errorf("add gen mapping: %w", err)
	}
	return nil
}

// ListGenMappings 列出快照内全部生成映射。
func (s *SnapshotStore) ListGenMappings(snapshotID int64) ([]*model.GenMapping, error) {
	rows, err := s.db.Query(`SELECT id, snapshot_id, output_path, generator_path, declared
		FROM gen_mappings WHERE snapshot_id = ? ORDER BY output_path`, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("list gen mappings: %w", err)
	}
	defer rows.Close()
	var out []*model.GenMapping
	for rows.Next() {
		var m model.GenMapping
		if err := rows.Scan(&m.ID, &m.SnapshotID, &m.Output, &m.Generator, &m.Declared); err != nil {
			return nil, fmt.Errorf("scan gen mapping: %w", err)
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}

// GetGenMapping 按输出路径取生成映射。
func (s *SnapshotStore) GetGenMapping(snapshotID int64, output string) (*model.GenMapping, error) {
	row := s.db.QueryRow(`SELECT id, snapshot_id, output_path, generator_path, declared
		FROM gen_mappings WHERE snapshot_id = ? AND output_path = ?`, snapshotID, output)
	var m model.GenMapping
	if err := row.Scan(&m.ID, &m.SnapshotID, &m.Output, &m.Generator, &m.Declared); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("get gen mapping: %w", err)
	}
	return &m, nil
}

// MarkGenMappingUndeclared 将快照中全部生成映射标记为未声明（模拟生成器边缺失）。
func (s *SnapshotStore) MarkGenMappingUndeclared(snapshotID int64, output string) error {
	_, err := s.db.Exec(
		`UPDATE gen_mappings SET declared = 0 WHERE snapshot_id = ? AND output_path = ?`,
		snapshotID, output)
	if err != nil {
		return fmt.Errorf("mark gen mapping undeclared: %w", err)
	}
	return nil
}

// SnapshotExists 检查快照是否存在。
func (s *SnapshotStore) SnapshotExists(id int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM snapshots WHERE id = ?`, id).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("snapshot exists: %w", err)
	}
	return n > 0, nil
}

// ListChangedSnapshotFiles 返回快照中状态为 changed/generated 的文件（对比后写入）。
func (s *SnapshotStore) UpdateFileState(snapshotID int64, path string, state model.FileState) error {
	_, err := s.db.Exec(`UPDATE snapshot_files SET state = ? WHERE snapshot_id = ? AND path = ?`,
		state, snapshotID, path)
	if err != nil {
		return fmt.Errorf("update file state: %w", err)
	}
	return nil
}

// ResetFileStates 把快照所有文件状态重置为 unchanged（重新对比前调用）。
func (s *SnapshotStore) ResetFileStates(snapshotID int64) error {
	_, err := s.db.Exec(`UPDATE snapshot_files SET state = 'unchanged' WHERE snapshot_id = ?`, snapshotID)
	if err != nil {
		return fmt.Errorf("reset file states: %w", err)
	}
	return nil
}

// ListFilePaths 返回快照全部文件路径。
func (s *SnapshotStore) ListFilePaths(snapshotID int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT path FROM snapshot_files WHERE snapshot_id = ?`, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("list file paths: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("scan file path: %w", err)
		}
		out = append(out, p)
	}
	return out, nil
}

// DepsReport 汇总快照图信息。
type DepsReport struct {
	Snapshot    *model.Snapshot     `json:"snapshot"`
	Files       []*model.FileEntry  `json:"files"`
	Edges       []*model.DepEdge    `json:"edges"`
	GenMappings []*model.GenMapping `json:"gen_mappings"`
}

// BuildDepsReport 一次性取回快照及其文件/边/生成映射。
func (s *SnapshotStore) BuildDepsReport(snapshotID int64) (*DepsReport, error) {
	snap, err := s.GetSnapshot(snapshotID)
	if err != nil {
		return nil, err
	}
	files, err := s.ListFiles(snapshotID)
	if err != nil {
		return nil, err
	}
	edges, err := s.ListEdges(snapshotID)
	if err != nil {
		return nil, err
	}
	gms, err := s.ListGenMappings(snapshotID)
	if err != nil {
		return nil, err
	}
	return &DepsReport{Snapshot: snap, Files: files, Edges: edges, GenMappings: gms}, nil
}

// SnapshotHasFile 判断快照是否包含指定路径。
func (s *SnapshotStore) SnapshotHasFile(snapshotID int64, path string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM snapshot_files WHERE snapshot_id = ? AND path = ?`,
		snapshotID, path).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("snapshot has file: %w", err)
	}
	return n > 0, nil
}

// TrimPrefixes 对路径集合做共同前缀精简（诊断展示用）。
func TrimPrefixes(paths []string) []string {
	if len(paths) == 0 {
		return paths
	}
	prefix := paths[0]
	for _, p := range paths[1:] {
		for !strings.HasPrefix(p, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		out = append(out, strings.TrimPrefix(p, prefix))
	}
	return out
}
