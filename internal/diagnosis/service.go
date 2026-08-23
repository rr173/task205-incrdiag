// Package diagnosis 负责增量失效诊断的生命周期：创建、分析、解释、关闭。
package diagnosis

import (
	"fmt"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/propagation"
	"task205-incrdiag/internal/store"
)

// Service 诊断服务。
type Service struct {
	diags *store.DiagnosisStore
	snaps *store.SnapshotStore
}

// NewService 构造诊断服务。
func NewService(diags *store.DiagnosisStore, snaps *store.SnapshotStore) *Service {
	return &Service{diags: diags, snaps: snaps}
}

// Create 为快照对创建诊断（同一快照对只允许一个）。
func (s *Service) Create(baseID, headID int64) (*model.Diagnosis, error) {
	if baseID == headID {
		return nil, fmt.Errorf("%w: base and head snapshots must differ", model.ErrInvalidInput)
	}
	for _, id := range []int64{baseID, headID} {
		exists, err := s.snaps.SnapshotExists(id)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, fmt.Errorf("%w: snapshot %d", model.ErrNotFound, id)
		}
	}
	// 已存在同快照对诊断：返回冲突。
	if _, err := s.diags.FindDiagnosisBySnapshots(baseID, headID); err == nil {
		return nil, fmt.Errorf("%w: diagnosis for snapshots %d/%d already exists",
			model.ErrConflict, baseID, headID)
	} else if !model.IsNotFound(err) {
		return nil, err
	}
	return s.diags.CreateDiagnosis(baseID, headID)
}

// Get 读取诊断。
func (s *Service) Get(id int64) (*model.Diagnosis, error) {
	return s.diags.GetDiagnosis(id)
}

// List 列出全部诊断。
func (s *Service) List() ([]*model.Diagnosis, error) {
	return s.diags.ListDiagnoses()
}

// Run 执行失效传播分析并持久化结果；诊断状态推进 pending -> gap_found / explained。
func (s *Service) Run(id int64) (*model.Diagnosis, *propagation.Analysis, error) {
	d, err := s.diags.GetDiagnosis(id)
	if err != nil {
		return nil, nil, err
	}
	if d.Status != model.DiagPending && d.Status != model.DiagGapFound && d.Status != model.DiagExplained {
		return nil, nil, fmt.Errorf("%w: diagnosis %d is %s, cannot rerun", model.ErrBadState, id, d.Status)
	}
	baseFiles, err := s.snaps.ListFiles(d.BaseSnapshotID)
	if err != nil {
		return nil, nil, err
	}
	headFiles, err := s.snaps.ListFiles(d.HeadSnapshotID)
	if err != nil {
		return nil, nil, err
	}
	headEdges, err := s.snaps.ListEdges(d.HeadSnapshotID)
	if err != nil {
		return nil, nil, err
	}
	headGens, err := s.snaps.ListGenMappings(d.HeadSnapshotID)
	if err != nil {
		return nil, nil, err
	}
	declaredEdges := make([]*model.DepEdge, 0, len(headEdges))
	for _, edge := range headEdges {
		if edge.Kind == model.EdgeDeclared {
			declaredEdges = append(declaredEdges, edge)
		}
	}
	an, err := propagation.Analyze(baseFiles, headFiles, declaredEdges, headGens)
	if err != nil {
		return nil, nil, err
	}
	status := model.DiagGapFound
	firstOut, firstGen := "", ""
	if an.FirstGap != nil {
		firstOut, firstGen = an.FirstGap.Output, an.FirstGap.Generator
	} else {
		status = model.DiagExplained // 无缺口视为已解释（无增量编译遗漏）
	}
	if err := s.diags.UpdateDiagnosisResult(id, status,
		an.ChangedCount, an.InvalidatedCount, len(an.MissingGen), firstOut, firstGen); err != nil {
		return nil, nil, err
	}
	if err := s.diags.SaveInvalidationPaths(id, an.Paths); err != nil {
		return nil, nil, err
	}
	updated, _ := s.diags.GetDiagnosis(id)
	return updated, an, nil
}

// Explain 记录解释：确认误报或补充生成器依赖；状态 -> explained。
func (s *Service) Explain(id int64, explanation string) (*model.Diagnosis, error) {
	d, err := s.diags.GetDiagnosis(id)
	if err != nil {
		return nil, err
	}
	if d.Status != model.DiagGapFound {
		return nil, fmt.Errorf("%w: diagnosis %d is %s, only gap_found can be explained",
			model.ErrBadState, id, d.Status)
	}
	if explanation == "" {
		return nil, fmt.Errorf("%w: explanation required", model.ErrInvalidInput)
	}
	if err := s.diags.ExplainDiagnosis(id, explanation); err != nil {
		return nil, err
	}
	return s.diags.GetDiagnosis(id)
}

// Close 关闭诊断：explained -> closed。
func (s *Service) Close(id int64) (*model.Diagnosis, error) {
	d, err := s.diags.GetDiagnosis(id)
	if err != nil {
		return nil, err
	}
	if d.Status != model.DiagExplained {
		return nil, fmt.Errorf("%w: diagnosis %d is %s, only explained can be closed",
			model.ErrBadState, id, d.Status)
	}
	if err := s.diags.CloseDiagnosis(id); err != nil {
		return nil, err
	}
	return s.diags.GetDiagnosis(id)
}

// Paths 返回诊断的失效传播路径。
func (s *Service) Paths(id int64) ([]model.InvalidationPath, error) {
	if _, err := s.diags.GetDiagnosis(id); err != nil {
		return nil, err
	}
	return s.diags.GetInvalidationPaths(id)
}

// ListBySnapshot 列出与指定快照相关的诊断。
func (s *Service) ListBySnapshot(snapshotID int64) ([]*model.Diagnosis, error) {
	return s.diags.ListDiagnosesBySnapshot(snapshotID)
}
