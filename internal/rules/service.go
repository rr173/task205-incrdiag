// Package rules 负责诊断规则的登记、发布与应用（自动补边）。
package rules

import (
	"fmt"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/store"
)

// Service 规则服务。
type Service struct {
	rules *store.RuleStore
}

// NewService 构造规则服务。
func NewService(rules *store.RuleStore) *Service { return &Service{rules: rules} }

// Create 创建草稿规则。
func (s *Service) Create(r *model.Rule) (*model.Rule, error) {
	return s.rules.CreateRule(r)
}

// Get 读取规则。
func (s *Service) Get(id int64) (*model.Rule, error) {
	return s.rules.GetRule(id)
}

// List 列出全部规则。
func (s *Service) List() ([]*model.Rule, error) {
	return s.rules.ListRules()
}

// Update 更新草稿规则。
func (s *Service) Update(id int64, genPattern, outPattern string) (*model.Rule, error) {
	return s.rules.UpdateRule(id, genPattern, outPattern)
}

// Publish 发布规则（draft -> published，版本 +1）。
func (s *Service) Publish(id int64) (*model.Rule, error) {
	return s.rules.PublishRule(id)
}

// Retire 停用规则。
func (s *Service) Retire(id int64) (*model.Rule, error) {
	return s.rules.RetireRule(id)
}

// Versions 列出规则版本历史。
func (s *Service) Versions(id int64) ([]*model.RuleVersion, error) {
	if _, err := s.rules.GetRule(id); err != nil {
		return nil, err
	}
	return s.rules.ListRuleVersions(id)
}

// ApplyToSnapshot 将已发布规则应用到快照：为匹配输出路径的生成文件补登记
// 推断生成器依赖边与生成映射（declared=true）。返回补边数量。
// 归档后的快照构建图不可变，禁止任何写入，返回 ErrArchived。
func (s *Service) ApplyToSnapshot(snaps *store.SnapshotStore, snapshotID int64) (int, error) {
	snap, err := snaps.GetSnapshot(snapshotID)
	if err != nil {
		return 0, err
	}
	if err := checkApplicable(snap); err != nil {
		return 0, err
	}
	published, err := s.rules.ListPublishedRules()
	if err != nil {
		return 0, err
	}
	if len(published) == 0 {
		return 0, nil
	}
	files, err := snaps.ListFiles(snapshotID)
	if err != nil {
		return 0, err
	}
	existing, err := snaps.ListGenMappings(snapshotID)
	if err != nil {
		return 0, err
	}
	type mappingState struct {
		declared bool
		gen      string
	}
	haveMapping := make(map[string]*mappingState)
	for _, m := range existing {
		haveMapping[m.Output] = &mappingState{declared: m.Declared, gen: m.Generator}
	}
	applied := 0
	for _, f := range files {
		if f.Kind != model.FileGenerated {
			continue
		}
		matches := store.RuleMatchSet(published, f.Path)
		if len(matches) == 0 {
			continue
		}
		// 取第一个匹配规则，生成器路径为规则生成器模式（不含通配）。
		gen := stripWildcard(matches[0].GeneratorPattern)
		if gen == "" || gen == f.Path {
			continue
		}
		st := haveMapping[f.Path]
		if st != nil && st.declared {
			continue // 已声明映射，跳过
		}
		if st == nil {
			// 无映射：登记生成映射（declared=true）。
			if err := snaps.AddGenMapping(snapshotID, &model.GenMapping{
				SnapshotID: snapshotID,
				Output:     f.Path,
				Generator:  gen,
				Declared:   true,
			}); err != nil {
				return applied, err
			}
			haveMapping[f.Path] = &mappingState{declared: true, gen: gen}
		} else {
			// 已有未声明映射：升级为声明（保留原生成器）。
			if st.gen != "" {
				gen = st.gen
			}
			if err := snaps.AddGenMapping(snapshotID, &model.GenMapping{
				SnapshotID: snapshotID,
				Output:     f.Path,
				Generator:  gen,
				Declared:   true,
			}); err != nil {
				return applied, err
			}
			haveMapping[f.Path].declared = true
		}
		// 补一条推断边，确保后续分析不再报缺口。
		if err := snaps.AddEdge(snapshotID, &model.DepEdge{
			SnapshotID: snapshotID,
			From:       gen,
			To:         f.Path,
			Kind:       model.EdgeInferred,
			State:      model.EdgeActive,
			Reason:     fmt.Sprintf("applied rule %s", matches[0].Name),
		}); err != nil {
			return applied, err
		}
		applied++
	}
	if applied > 0 {
		if err := snaps.UpdateSnapshotCounts(snapshotID); err != nil {
			return applied, err
		}
	}
	return applied, nil
}

// checkApplicable 校验快照可被规则补边：仅 receiving 与 comparable 可写，
// archived 快照的构建图不可变，禁止写入。
func checkApplicable(snap *model.Snapshot) error {
	switch snap.Status {
	case model.SnapshotReceiving, model.SnapshotComparable:
		return nil
	case model.SnapshotArchived:
		return fmt.Errorf("%w: snapshot %d is %s", model.ErrArchived, snap.ID, snap.Status)
	default:
		return fmt.Errorf("%w: unknown status %s", model.ErrBadState, snap.Status)
	}
}

// stripWildcard 取模式中第一个 '*' 之前的前缀作为生成器真实路径。
// 例：gen/gen_*.sh -> gen/gen_；gen/macros.inc -> gen/macros.inc。
func stripWildcard(pattern string) string {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '*' {
			return pattern[:i]
		}
	}
	return pattern
}
