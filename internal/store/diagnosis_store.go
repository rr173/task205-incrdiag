package store

import (
	"database/sql"
	"fmt"

	"task205-incrdiag/internal/model"
)

// DiagnosisStore 负责诊断与其失效路径的持久化。
type DiagnosisStore struct {
	db *sql.DB
}

// NewDiagnosisStore 构造 DiagnosisStore。
func NewDiagnosisStore(db *sql.DB) *DiagnosisStore { return &DiagnosisStore{db: db} }

// CreateDiagnosis 为快照对创建诊断；同一快照对只允许一个分析版本。
func (s *DiagnosisStore) CreateDiagnosis(baseID, headID int64) (*model.Diagnosis, error) {
	res, err := s.db.Exec(
		`INSERT INTO diagnoses (base_snapshot_id, head_snapshot_id, status, created_at)
		 VALUES (?, ?, 'pending', ?)`,
		baseID, headID, now())
	if err != nil {
		return nil, fmt.Errorf("create diagnosis: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.GetDiagnosis(id)
}

// GetDiagnosis 按 ID 读取诊断。
func (s *DiagnosisStore) GetDiagnosis(id int64) (*model.Diagnosis, error) {
	row := s.db.QueryRow(`SELECT id, base_snapshot_id, head_snapshot_id, status,
		changed_count, invalidated, missing_gen_count, first_gap_output, first_gap_gen,
		explanation, created_at, closed_at FROM diagnoses WHERE id = ?`, id)
	var (
		d       model.Diagnosis
		created string
		closed  sql.NullString
	)
	if err := row.Scan(&d.ID, &d.BaseSnapshotID, &d.HeadSnapshotID, &d.Status,
		&d.ChangedCount, &d.Invalidated, &d.MissingGenCount, &d.FirstGapOutput, &d.FirstGapGen,
		&d.Explanation, &created, &closed); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("get diagnosis: %w", err)
	}
	d.CreatedAt = parseTime(created)
	d.ClosedAt = nullableTime(closed)
	return &d, nil
}

// ListDiagnoses 列出全部诊断（按 ID 倒序）。
func (s *DiagnosisStore) ListDiagnoses() ([]*model.Diagnosis, error) {
	rows, err := s.db.Query(`SELECT id, base_snapshot_id, head_snapshot_id, status,
		changed_count, invalidated, missing_gen_count, first_gap_output, first_gap_gen,
		explanation, created_at, closed_at FROM diagnoses ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list diagnoses: %w", err)
	}
	defer rows.Close()
	var out []*model.Diagnosis
	for rows.Next() {
		var (
			d       model.Diagnosis
			created string
			closed  sql.NullString
		)
		if err := rows.Scan(&d.ID, &d.BaseSnapshotID, &d.HeadSnapshotID, &d.Status,
			&d.ChangedCount, &d.Invalidated, &d.MissingGenCount, &d.FirstGapOutput, &d.FirstGapGen,
			&d.Explanation, &created, &closed); err != nil {
			return nil, fmt.Errorf("scan diagnosis: %w", err)
		}
		d.CreatedAt = parseTime(created)
		d.ClosedAt = nullableTime(closed)
		out = append(out, &d)
	}
	return out, rows.Err()
}

// FindDiagnosisBySnapshots 查找指定快照对的诊断（不存在返回 ErrNotFound）。
func (s *DiagnosisStore) FindDiagnosisBySnapshots(baseID, headID int64) (*model.Diagnosis, error) {
	row := s.db.QueryRow(`SELECT id FROM diagnoses WHERE base_snapshot_id = ? AND head_snapshot_id = ?`,
		baseID, headID)
	var id int64
	if err := row.Scan(&id); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, fmt.Errorf("find diagnosis: %w", err)
	}
	return s.GetDiagnosis(id)
}

// UpdateDiagnosisResult 写入对比结果并推进状态。
func (s *DiagnosisStore) UpdateDiagnosisResult(id int64, status model.DiagnosisStatus,
	changed, invalidated, missingGen int, firstGapOutput, firstGapGen string) error {
	_, err := s.db.Exec(
		`UPDATE diagnoses SET status = ?, changed_count = ?, invalidated = ?,
		 missing_gen_count = ?, first_gap_output = ?, first_gap_gen = ? WHERE id = ?`,
		status, changed, invalidated, missingGen, firstGapOutput, firstGapGen, id)
	if err != nil {
		return fmt.Errorf("update diagnosis result: %w", err)
	}
	return nil
}

// ExplainDiagnosis 记录解释并转为已解释。
// 仅 gap_found 的诊断可被解释：必须先经分析发现缺口，解释才有意义；
// pending（未分析）、explained（已解释）、closed（已关闭）一律不匹配，不会改写。
func (s *DiagnosisStore) ExplainDiagnosis(id int64, explanation string) error {
	_, err := s.db.Exec(
		`UPDATE diagnoses SET status = 'explained', explanation = ? WHERE id = ? AND status = 'gap_found'`,
		explanation, id)
	if err != nil {
		return fmt.Errorf("explain diagnosis: %w", err)
	}
	return nil
}

// CloseDiagnosis 关闭诊断并记录关闭时间。
func (s *DiagnosisStore) CloseDiagnosis(id int64) error {
	_, err := s.db.Exec(
		`UPDATE diagnoses SET status = 'closed', closed_at = ? WHERE id = ?`,
		now(), id)
	if err != nil {
		return fmt.Errorf("close diagnosis: %w", err)
	}
	return nil
}

// SaveInvalidationPaths 覆盖保存诊断的失效传播路径。
func (s *DiagnosisStore) SaveInvalidationPaths(diagnosisID int64, paths []model.InvalidationPath) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin invalidation paths: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM invalidation_paths WHERE diagnosis_id = ?`, diagnosisID); err != nil {
		return fmt.Errorf("clear invalidation paths: %w", err)
	}
	for _, p := range paths {
		if _, err := tx.Exec(
			`INSERT INTO invalidation_paths (diagnosis_id, path, kind, hop, via)
			 VALUES (?, ?, ?, ?, ?)`,
			diagnosisID, p.Path, p.Kind, p.Hop, p.Via); err != nil {
			return fmt.Errorf("insert invalidation path: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit invalidation paths: %w", err)
	}
	return nil
}

// GetInvalidationPaths 读取诊断的失效传播路径。
func (s *DiagnosisStore) GetInvalidationPaths(diagnosisID int64) ([]model.InvalidationPath, error) {
	rows, err := s.db.Query(`SELECT path, kind, hop, via FROM invalidation_paths
		WHERE diagnosis_id = ? ORDER BY hop`, diagnosisID)
	if err != nil {
		return nil, fmt.Errorf("get invalidation paths: %w", err)
	}
	defer rows.Close()
	var out []model.InvalidationPath
	for rows.Next() {
		var p model.InvalidationPath
		if err := rows.Scan(&p.Path, &p.Kind, &p.Hop, &p.Via); err != nil {
			return nil, fmt.Errorf("scan invalidation path: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListDiagnosesBySnapshot 列出与指定快照相关的诊断。
func (s *DiagnosisStore) ListDiagnosesBySnapshot(snapshotID int64) ([]*model.Diagnosis, error) {
	rows, err := s.db.Query(`SELECT id, base_snapshot_id, head_snapshot_id, status,
		changed_count, invalidated, missing_gen_count, first_gap_output, first_gap_gen,
		explanation, created_at, closed_at FROM diagnoses
		WHERE base_snapshot_id = ? OR head_snapshot_id = ? ORDER BY id DESC`,
		snapshotID, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("list diagnoses by snapshot: %w", err)
	}
	defer rows.Close()
	var out []*model.Diagnosis
	for rows.Next() {
		var (
			d       model.Diagnosis
			created string
			closed  sql.NullString
		)
		if err := rows.Scan(&d.ID, &d.BaseSnapshotID, &d.HeadSnapshotID, &d.Status,
			&d.ChangedCount, &d.Invalidated, &d.MissingGenCount, &d.FirstGapOutput, &d.FirstGapGen,
			&d.Explanation, &created, &closed); err != nil {
			return nil, fmt.Errorf("scan diagnosis by snapshot: %w", err)
		}
		d.CreatedAt = parseTime(created)
		d.ClosedAt = nullableTime(closed)
		out = append(out, &d)
	}
	return out, rows.Err()
}

// ReopenDiagnosis 将已解释的诊断重新置为待分析（规则变化后重新分析前调用）。
func (s *DiagnosisStore) ReopenDiagnosis(id int64) error {
	_, err := s.db.Exec(
		`UPDATE diagnoses SET status = 'pending', explanation = '', closed_at = NULL WHERE id = ?`,
		id)
	if err != nil {
		return fmt.Errorf("reopen diagnosis: %w", err)
	}
	return nil
}

// CountOpenDiagnoses 统计未关闭诊断数。
func (s *DiagnosisStore) CountOpenDiagnoses() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM diagnoses WHERE status != 'closed'`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count open diagnoses: %w", err)
	}
	return n, nil
}
