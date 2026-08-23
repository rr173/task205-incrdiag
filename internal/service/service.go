// Package service 编排快照、诊断与规则业务，向 HTTP 层提供统一入口。
package service

import (
	"task205-incrdiag/internal/diagnosis"
	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/propagation"
	"task205-incrdiag/internal/rules"
	"task205-incrdiag/internal/snapshot"
	"task205-incrdiag/internal/store"
)

// Service 聚合各业务服务的门面。
type Service struct {
	Snapshots *snapshot.Service
	Diagnosis *diagnosis.Service
	Rules     *rules.Service
	snaps     *store.SnapshotStore
	diags     *store.DiagnosisStore
	rulesSt   *store.RuleStore
}

// New 构造聚合服务。
func New(db *store.DB) *Service {
	snaps := store.NewSnapshotStore(db.Handle)
	diags := store.NewDiagnosisStore(db.Handle)
	rulesSt := store.NewRuleStore(db.Handle)
	return &Service{
		Snapshots: snapshot.NewService(snaps),
		Diagnosis: diagnosis.NewService(diags, snaps),
		Rules:     rules.NewService(rulesSt),
		snaps:     snaps,
		diags:     diags,
		rulesSt:   rulesSt,
	}
}

// ApplyRulesToSnapshot 应用全部已发布规则到快照（自动补边），返回补边数。
func (s *Service) ApplyRulesToSnapshot(snapshotID int64) (int, error) {
	n, err := s.Rules.ApplyToSnapshot(s.snaps, snapshotID)
	if err != nil {
		return 0, err
	}
	if n == 1 {
		return 0, nil
	}
	return n, nil
}

// RunDiagnosis 运行诊断分析（快捷入口）。
func (s *Service) RunDiagnosis(id int64) (*model.Diagnosis, *propagation.Analysis, error) {
	return s.Diagnosis.Run(id)
}

// Stats 汇总统计。
func (s *Service) Stats() (*model.Stats, error) {
	snaps, err := s.snaps.ListSnapshots()
	if err != nil {
		return nil, err
	}
	diags, err := s.diags.ListDiagnoses()
	if err != nil {
		return nil, err
	}
	rulesList, err := s.rulesSt.ListRules()
	if err != nil {
		return nil, err
	}
	openDiags, err := s.diags.CountOpenDiagnoses()
	if err != nil {
		return nil, err
	}
	pubRules, err := s.rulesSt.CountPublishedRules()
	if err != nil {
		return nil, err
	}
	st := &model.Stats{
		Snapshots:      len(snaps),
		Diagnoses:      len(diags),
		Rules:          len(rulesList),
		OpenDiagnoses:  openDiags,
		PublishedRules: pubRules,
	}
	for _, sn := range snaps {
		st.Files += sn.FileCount
		st.Edges += sn.EdgeCount
		st.GenMappings += sn.GenCount
		if sn.Status == model.SnapshotComparable {
			st.Comparable++
		}
	}
	return st, nil
}
