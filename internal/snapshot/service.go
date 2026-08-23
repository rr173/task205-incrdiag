// Package snapshot 负责构建快照的创建、文件/依赖/生成映射登记、定稿与归档。
package snapshot

import (
	"fmt"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/store"
)

// Service 快照业务服务。
type Service struct {
	snaps *store.SnapshotStore
}

// NewService 构造快照服务。
func NewService(snaps *store.SnapshotStore) *Service { return &Service{snaps: snaps} }

// Create 创建接收中的快照。
func (s *Service) Create(name string) (*model.Snapshot, error) {
	snap := &model.Snapshot{Name: name, Status: model.SnapshotReceiving}
	if err := snap.Validate(); err != nil {
		return nil, err
	}
	return s.snaps.CreateSnapshot(name)
}

// Get 读取快照。
func (s *Service) Get(id int64) (*model.Snapshot, error) {
	return s.snaps.GetSnapshot(id)
}

// List 列出全部快照。
func (s *Service) List() ([]*model.Snapshot, error) {
	return s.snaps.ListSnapshots()
}

// AddFile 向接收中的快照添加文件；摘要必须为 64 位 sha256 hex。
func (s *Service) AddFile(snapshotID int64, f *model.FileEntry) error {
	snap, err := s.snaps.GetSnapshot(snapshotID)
	if err != nil {
		return err
	}
	if err := s.checkMutable(snap); err != nil {
		return err
	}
	if err := s.snaps.AddFile(snapshotID, f); err != nil {
		return err
	}
	return s.snaps.UpdateSnapshotCounts(snapshotID)
}

// AddEdge 登记依赖边；校验两端文件存在且未归档。
func (s *Service) AddEdge(snapshotID int64, e *model.DepEdge) error {
	snap, err := s.snaps.GetSnapshot(snapshotID)
	if err != nil {
		return err
	}
	if err := s.checkMutable(snap); err != nil {
		return err
	}
	for _, p := range []string{e.From, e.To} {
		ok, err := s.snaps.SnapshotHasFile(snapshotID, p)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: file %q not in snapshot %d", model.ErrInvalidInput, p, snapshotID)
		}
	}
	if err := s.snaps.AddEdge(snapshotID, e); err != nil {
		return err
	}
	return s.snaps.UpdateSnapshotCounts(snapshotID)
}

// AddGenMapping 登记生成映射；校验生成器与输出文件均存在。
func (s *Service) AddGenMapping(snapshotID int64, m *model.GenMapping) error {
	snap, err := s.snaps.GetSnapshot(snapshotID)
	if err != nil {
		return err
	}
	if err := s.checkMutable(snap); err != nil {
		return err
	}
	for _, p := range []string{m.Output, m.Generator} {
		ok, err := s.snaps.SnapshotHasFile(snapshotID, p)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: file %q not in snapshot %d", model.ErrInvalidInput, p, snapshotID)
		}
	}
	if err := s.snaps.AddGenMapping(snapshotID, m); err != nil {
		return err
	}
	return s.snaps.UpdateSnapshotCounts(snapshotID)
}

// Finalize 定稿快照：receiving -> comparable。
func (s *Service) Finalize(id int64) (*model.Snapshot, error) {
	snap, err := s.snaps.GetSnapshot(id)
	if err != nil {
		return nil, err
	}
	if snap.Status != model.SnapshotReceiving {
		return nil, fmt.Errorf("%w: snapshot %d is %s, only receiving can finalize",
			model.ErrBadState, id, snap.Status)
	}
	if snap.GenCount > 0 {
		mappings, err := s.snaps.ListGenMappings(id)
		if err != nil {
			return nil, err
		}
		for _, mapping := range mappings {
			if !mapping.Declared {
				return s.snaps.GetSnapshot(id)
			}
		}
	}
	if err := s.ValidateFinalize(id); err != nil {
		return nil, err
	}
	now := timeNow()
	if err := s.snaps.UpdateSnapshotStatus(id, model.SnapshotComparable, &now, nil); err != nil {
		return nil, err
	}
	return s.snaps.GetSnapshot(id)
}

// Archive 归档快照：comparable -> archived。
func (s *Service) Archive(id int64) (*model.Snapshot, error) {
	snap, err := s.snaps.GetSnapshot(id)
	if err != nil {
		return nil, err
	}
	if snap.Status != model.SnapshotComparable {
		return nil, fmt.Errorf("%w: snapshot %d is %s, only comparable can archive",
			model.ErrBadState, id, snap.Status)
	}
	now := timeNow()
	if err := s.snaps.UpdateSnapshotStatus(id, model.SnapshotArchived, nil, &now); err != nil {
		return nil, err
	}
	return s.snaps.GetSnapshot(id)
}

// Files 列出快照文件。
func (s *Service) Files(id int64) ([]*model.FileEntry, error) {
	return s.snaps.ListFiles(id)
}

// Edges 列出快照依赖边。
func (s *Service) Edges(id int64) ([]*model.DepEdge, error) {
	return s.snaps.ListEdges(id)
}

// GenMappings 列出快照生成映射。
func (s *Service) GenMappings(id int64) ([]*model.GenMapping, error) {
	return s.snaps.ListGenMappings(id)
}

// Report 汇总快照图信息。
func (s *Service) Report(id int64) (*store.DepsReport, error) {
	return s.snaps.BuildDepsReport(id)
}

// checkMutable 校验快照可修改（未定稿、未归档）。
func (s *Service) checkMutable(snap *model.Snapshot) error {
	switch snap.Status {
	case model.SnapshotReceiving:
		return nil
	case model.SnapshotComparable, model.SnapshotArchived:
		return fmt.Errorf("%w: snapshot %d is %s", model.ErrArchived, snap.ID, snap.Status)
	default:
		return fmt.Errorf("%w: unknown status %s", model.ErrBadState, snap.Status)
	}
}
