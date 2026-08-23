// Package graph 提供依赖图的构建、生成映射推断、循环检测与查询视图。
package graph

import (
	"sort"

	"task205-incrdiag/internal/model"
)

// View 是快照依赖图的对外查询视图。
type View struct {
	Graph       *Graph           `json:"-"`
	Files       []*model.FileEntry `json:"files"`
	Edges       []*model.DepEdge   `json:"edges"`
	GenMappings []*model.GenMapping `json:"gen_mappings"`
	NodeCount   int              `json:"node_count"`
	EdgeCount   int              `json:"edge_count"`
}

// BuildView 从快照文件、边与生成映射构建图视图。
func BuildView(files []*model.FileEntry, edges []*model.DepEdge,
	genMappings []*model.GenMapping) (*View, error) {
	g, err := New(files, edges)
	if err != nil {
		return nil, err
	}
	return &View{
		Graph:       g,
		Files:       files,
		Edges:       edges,
		GenMappings: genMappings,
		NodeCount:   len(g.Nodes),
		EdgeCount:   len(g.Edges),
	}, nil
}

// SortedPaths 返回图内全部路径（字典序）。
func (v *View) SortedPaths() []string {
	paths := make([]string, 0, len(v.Graph.Nodes))
	for p := range v.Graph.Nodes {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

// DirectDeps 返回 path 的直接出边依赖（path 依赖谁）。
func (v *View) DirectDeps(path string) []string {
	node, ok := v.Graph.Nodes[path]
	if !ok {
		return nil
	}
	out := append([]string{}, node.Outs...)
	sort.Strings(out)
	return out
}

// DirectDependents 返回直接依赖 path 的节点（谁依赖 path）。
func (v *View) DirectDependents(path string) []string {
	node, ok := v.Graph.Nodes[path]
	if !ok {
		return nil
	}
	out := append([]string{}, node.Ins...)
	sort.Strings(out)
	return out
}

// TransitiveDependents 返回传递依赖 path 的全部节点（沿入边 BFS）。
func (v *View) TransitiveDependents(path string) []string {
	hop := v.Graph.ReversePropagate([]string{path})
	seen := make(map[string]bool)
	for p, h := range hop {
		if h > 0 && p != path {
			seen[p] = true
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// HasEdge 判断依赖边是否存在（任一方向）。
func (v *View) HasEdge(from, to string) bool {
	node, ok := v.Graph.Nodes[from]
	if !ok {
		return false
	}
	for _, o := range node.Outs {
		if o == to {
			return true
		}
	}
	return false
}

// GeneratorOf 返回生成指定输出的生成器（无则空串）。
func (v *View) GeneratorOf(output string) string {
	for _, m := range v.GenMappings {
		if m.Output == output {
			return m.Generator
		}
	}
	return ""
}

// KindOf 返回文件种类。
func (v *View) KindOf(path string) model.FileKind {
	for _, f := range v.Files {
		if f.Path == path {
			return f.Kind
		}
	}
	return model.FileSource
}
