package snapshot

import (
	"fmt"

	"task205-incrdiag/internal/graph"
	"task205-incrdiag/internal/model"
)

// ValidateFinalize 定稿前的完整性校验：
//  1. 文件清单非空；
//  2. 依赖边两端文件都存在；
//  3. 生成映射的生成器与输出文件都存在（不论是否声明）；
//  4. 生成映射集合无循环（生成器链成环是非法构建图，隐式链亦不可绕过）。
func (s *Service) ValidateFinalize(id int64) error {
	files, err := s.snaps.ListFiles(id)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%w: snapshot %d has no files", model.ErrInvalidInput, id)
	}
	paths := make(map[string]bool, len(files))
	for _, f := range files {
		paths[f.Path] = true
	}
	edges, err := s.snaps.ListEdges(id)
	if err != nil {
		return err
	}
	for _, e := range edges {
		if !paths[e.From] {
			return fmt.Errorf("%w: edge from %q not in snapshot %d", model.ErrInvalidInput, e.From, id)
		}
		if !paths[e.To] {
			return fmt.Errorf("%w: edge to %q not in snapshot %d", model.ErrInvalidInput, e.To, id)
		}
	}
	gms, err := s.snaps.ListGenMappings(id)
	if err != nil {
		return err
	}
	for _, m := range gms {
		// 不论是否声明，生成映射的生成器与输出文件都必须存在于快照中；
		// 否则隐式生成器链可绕过完整性校验。
		if !paths[m.Generator] {
			return fmt.Errorf("%w: gen mapping generator %q not in snapshot %d", model.ErrInvalidInput, m.Generator, id)
		}
		if !paths[m.Output] {
			return fmt.Errorf("%w: gen mapping output %q not in snapshot %d", model.ErrInvalidInput, m.Output, id)
		}
	}
	if cycle, err := graph.DetectCycle(gms); err != nil {
		return err
	} else if len(cycle) > 0 {
		return fmt.Errorf("%w: circular generator chain %v", model.ErrCycle, cycle)
	}
	return nil
}

// ValidateDigestShape 校验摘要格式（64 位 sha256 hex）。
func ValidateDigestShape(digest string) bool {
	if len(digest) != 64 {
		return false
	}
	for _, c := range digest {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
