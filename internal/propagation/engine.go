// Package propagation 实现增量失效传播：对比快照、沿依赖边传播影响、定位首个缺失生成器边。
package propagation

import (
	"fmt"
	"sort"

	"task205-incrdiag/internal/graph"
	"task205-incrdiag/internal/model"
)

// Diff 前后快照的对比结果。
type Diff struct {
	Changed   []*model.ChangedFile `json:"changed"`
	Missing   []string             `json:"missing"` // head 缺失而 base 存在的文件
	SameCount int                  `json:"same_count"`
	Graph     *graph.Graph         `json:"-"`
	GenMaps   []*model.GenMapping  `json:"gen_mappings"`
}

// CompareSnapshots 对比 base 与 head 的文件清单，返回变更文件集合。
// head 文件按 (kind, digest) 与 base 比对：
//   - base 无此路径           -> 新增（changed）
//   - digest 不同             -> 变更（changed）
//   - digest 相同             -> unchanged
//
// base 有而 head 无           -> missing
func CompareSnapshots(baseFiles, headFiles []*model.FileEntry) *Diff {
	baseByPath := make(map[string]*model.FileEntry, len(baseFiles))
	for _, f := range baseFiles {
		baseByPath[f.Path] = f
	}
	headByPath := make(map[string]*model.FileEntry, len(headFiles))
	for _, f := range headFiles {
		headByPath[f.Path] = f
	}

	d := &Diff{}
	var same int
	seen := make(map[string]bool)
	for _, hf := range headFiles {
		seen[hf.Path] = true
		bf, ok := baseByPath[hf.Path]
		cf := &model.ChangedFile{Path: hf.Path, Kind: hf.Kind, NewDigest: hf.Digest}
		switch {
		case !ok:
			cf.State = model.FileStateChanged
			d.Changed = append(d.Changed, cf)
		case bf.Digest != hf.Digest:
			cf.State = model.FileStateChanged
			cf.OldDigest = bf.Digest
			d.Changed = append(d.Changed, cf)
		default:
			cf.State = model.FileStateUnchanged
			same++
		}
	}
	for _, bf := range baseFiles {
		if !seen[bf.Path] {
			d.Missing = append(d.Missing, bf.Path)
		}
	}
	sort.Slice(d.Changed, func(i, j int) bool { return d.Changed[i].Path < d.Changed[j].Path })
	sort.Strings(d.Missing)
	d.SameCount = same
	return d
}

// Analysis 一次失效传播分析的完整结果。
type Analysis struct {
	ChangedCount     int                      `json:"changed_count"`
	Invalidated      []string                 `json:"invalidated"`
	InvalidatedCount int                      `json:"invalidated_count"`
	MissingGen       []*model.GenMapping      `json:"missing_gen"`
	FirstGap         *model.GenMapping        `json:"first_gap,omitempty"`
	Paths            []model.InvalidationPath `json:"paths"`
}

// Analyze 执行失效传播：
//  1. 对比 base/head 文件；
//  2. 从全部变更文件出发沿依赖图反向 BFS，得到受影响集合；
//  3. 对变更过的生成文件，检查是否缺少推断生成器边，收集缺口并按路径排序，
//     第一个缺口即"首个缺失边"（增量编译遗漏的根因）。
//
// 图构建时合并显式登记边与从已声明生成映射推断的生成器边，使生成器变更可沿
// 推断边（output -> generator）传播至生成输出及下游文件。
func Analyze(baseFiles, headFiles []*model.FileEntry,
	headEdges []*model.DepEdge, headGenMaps []*model.GenMapping) (*Analysis, error) {

	d := CompareSnapshots(baseFiles, headFiles)
	edges := mergeInferredEdges(headEdges, headGenMaps)
	g, err := graph.New(headFiles, edges)
	if err != nil {
		return nil, fmt.Errorf("build graph: %w", err)
	}

	seeds := make([]string, 0, len(d.Changed))
	changedSet := make(map[string]bool)
	generatorSet := make(map[string]bool)
	for _, c := range d.Changed {
		seeds = append(seeds, c.Path)
		changedSet[c.Path] = true
	}
	// 缺失文件也视为需要触发失效（它的依赖者需要重编译）。
	for _, m := range d.Missing {
		seeds = append(seeds, m)
		changedSet[m] = true
	}
	// 生成器集合：head 快照中生成映射的生成器路径。
	for _, gm := range headGenMaps {
		generatorSet[gm.Generator] = true
	}

	hop := g.ReversePropagate(seeds)

	// 受影响集合 = 所有 hop>=0 的文件（含 seeds 本身），按 hop 排序。
	type hv struct {
		path string
		hop  int
	}
	affected := make([]hv, 0, len(hop))
	for p, h := range hop {
		affected = append(affected, hv{p, h})
	}
	sort.Slice(affected, func(i, j int) bool {
		if affected[i].hop == affected[j].hop {
			return affected[i].path < affected[j].path
		}
		return affected[i].hop < affected[j].hop
	})

	invalidated := make([]string, 0, len(affected))
	paths := make([]model.InvalidationPath, 0, len(affected))
	for _, a := range affected {
		if a.hop == 0 {
			// 种子自身：变更文件。
			kind := "changed"
			if _, isMiss := find(d.Missing, a.path); isMiss {
				kind = "missing"
			}
			invalidated = append(invalidated, a.path)
			paths = append(paths, model.InvalidationPath{Path: a.path, Kind: kind, Hop: a.hop})
			continue
		}
		invalidated = append(invalidated, a.path)
		via := viaOf(g, a.path, hop)
		paths = append(paths, model.InvalidationPath{Path: a.path, Kind: "invalidated", Hop: a.hop, Via: via})
	}

	missingGen := g.MissingGenEdges(headGenMaps, changedSet, generatorSet)

	an := &Analysis{
		ChangedCount:     len(d.Changed),
		Invalidated:      invalidated,
		InvalidatedCount: len(invalidated),
		MissingGen:       missingGen,
		Paths:            paths,
	}
	if len(missingGen) > 0 {
		an.FirstGap = missingGen[0]
	}
	return an, nil
}

// viaOf 找到一条从任意 hop 更小的节点指向 path 的依赖来源。
// path 依赖 via（path 的 Out 边指向 via），via 变更导致 path 失效。
func viaOf(g *graph.Graph, path string, hop map[string]int) string {
	node, ok := g.Nodes[path]
	if !ok {
		return ""
	}
	for _, dep := range node.Outs {
		if h, seen := hop[dep]; seen && h < hop[path] {
			return dep
		}
	}
	return ""
}

// mergeInferredEdges 合并快照显式登记的依赖边与从已声明生成映射推断出的
// 生成器依赖边。推断边方向 output -> generator（输出依赖生成器，生成器变更
// -> 输出失效），与显式登记的推断边语义一致，并按 (from, to) 去重以避免
// 显式边与推断边重复。EdgeInvalidated 状态的边一律丢弃。
func mergeInferredEdges(headEdges []*model.DepEdge, headGenMaps []*model.GenMapping) []*model.DepEdge {
	inferred := graph.InferGeneratorEdges(headGenMaps)
	out := make([]*model.DepEdge, 0, len(headEdges)+len(inferred))
	seen := make(map[string]bool, len(headEdges)+len(inferred))
	add := func(e *model.DepEdge) {
		if e.State == model.EdgeInvalidated {
			return
		}
		k := e.From + "\x00" + e.To
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, e)
	}
	for _, e := range headEdges {
		add(e)
	}
	for _, ie := range inferred {
		add(&model.DepEdge{
			From:   ie.Output,
			To:     ie.Generator,
			Kind:   model.EdgeInferred,
			State:  model.EdgeActive,
			Reason: "inferred from declared gen mapping",
		})
	}
	return out
}

func find(list []string, target string) (string, bool) {
	for _, s := range list {
		if s == target {
			return s, true
		}
	}
	return "", false
}
