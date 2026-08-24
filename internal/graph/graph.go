// Package graph 负责依赖图的构建、生成映射推断与循环生成边检测。
package graph

import (
	"sort"

	"task205-incrdiag/internal/model"
)

// Node 图中的文件节点视图。
type Node struct {
	Path string         `json:"path"`
	Kind model.FileKind `json:"kind"`
	Outs []string       `json:"outs"` // 本节点依赖的路径（出边）
	Ins  []string       `json:"ins"`  // 依赖本节点的路径（入边）
}

// Graph 是快照依赖图的只读视图。
type Graph struct {
	Nodes map[string]*Node `json:"nodes"`
	Edges []*model.DepEdge `json:"edges"`
}

// New 从快照文件与边构建图。declared 与 inferred 边均参与传播：
// inferred 边（output -> generator）使生成器变更可沿边反向失效生成输出及下游。
// 仅 EdgeInvalidated 状态的边被跳过。
func New(files []*model.FileEntry, edges []*model.DepEdge) (*Graph, error) {
	g := &Graph{Nodes: make(map[string]*Node)}
	for _, f := range files {
		g.Nodes[f.Path] = &Node{Path: f.Path, Kind: f.Kind}
	}
	for _, e := range edges {
		if e.State == model.EdgeInvalidated {
			continue // 失效边不再参与传播
		}
		from, okF := g.Nodes[e.From]
		to, okT := g.Nodes[e.To]
		if !okF || !okT {
			continue // 悬空边跳过（定稿校验已保证，双保险）
		}
		from.Outs = append(from.Outs, e.To)
		to.Ins = append(to.Ins, e.From)
		g.Edges = append(g.Edges, e)
	}
	for _, n := range g.Nodes {
		sort.Strings(n.Outs)
		sort.Strings(n.Ins)
	}
	return g, nil
}

// ReversePropagate 从 seed 出发，沿依赖反向（入边）做 BFS，返回可达集合。
// 语义：seed 变更，所有依赖它的文件都要重编译。
func (g *Graph) ReversePropagate(seed []string) map[string]int {
	hop := make(map[string]int)
	queue := make([]string, 0, len(seed))
	for _, p := range seed {
		hop[p] = 0
		queue = append(queue, p)
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		node, ok := g.Nodes[cur]
		if !ok {
			continue
		}
		for _, dep := range node.Ins {
			if _, seen := hop[dep]; seen {
				continue
			}
			hop[dep] = hop[cur] + 1
			queue = append(queue, dep)
		}
	}
	return hop
}

// MissingGenEdges 找出增量编译遗漏的生成器缺口。
// 规则：对每条生成映射（Output 由 Generator 生成）：
//   - 映射已显式声明（Declared）或已有推断边覆盖 -> 不算缺口；
//   - 生成器变更而输出未同步（构建未重跑） -> 缺口；
//   - 输出变更但缺少生成器边解释其来源 -> 缺口。
//
// 返回按输出路径排序的缺口列表，第一个即"首个缺失边"。
func (g *Graph) MissingGenEdges(genMappings []*model.GenMapping,
	changed, generators map[string]bool) []*model.GenMapping {
	// 已有生成器边覆盖集合：推断边方向 output -> generator，From 为输出，
	// 故以 e.From 标记该输出已被生成器边覆盖，不再算缺口。
	covered := make(map[string]bool)
	for _, e := range g.Edges {
		if e.Kind == model.EdgeInferred {
			covered[e.From] = true
		}
	}
	var missing []*model.GenMapping
	for _, m := range genMappings {
		if m.Declared {
			continue // 显式声明的映射不算缺口
		}
		if covered[m.Output] {
			continue // 已有推断边覆盖
		}
		genChanged := generators[m.Generator]
		outChanged := changed[m.Output]
		if !genChanged && !outChanged {
			continue // 生成器与输出都未变更，无遗漏
		}
		missing = append(missing, m)
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i].Output < missing[j].Output })
	return missing
}

// DetectCycle 检测生成映射集合中是否存在循环（生成器链成环）。
// 返回环路径（按字母序起点）或 nil。
func DetectCycle(genMappings []*model.GenMapping) ([]string, error) {
	// 生成器 -> 输出的邻接表。
	adj := make(map[string][]string)
	for _, m := range genMappings {
		adj[m.Generator] = append(adj[m.Generator], m.Output)
	}
	keys := make([]string, 0, len(adj))
	for k := range adj {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int)
	stack := []string{}

	var dfs func(node string) []string
	dfs = func(node string) []string {
		color[node] = gray
		stack = append(stack, node)
		for _, next := range adj[node] {
			if color[next] == gray {
				// 找到环：从 next 开始截取栈。
				idx := -1
				for i, s := range stack {
					if s == next {
						idx = i
						break
					}
				}
				cycle := append([]string{}, stack[idx:]...)
				cycle = append(cycle, next)
				return cycle
			}
			if color[next] == white {
				if c := dfs(next); c != nil {
					return c
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[node] = black
		return nil
	}
	for _, k := range keys {
		if color[k] == white {
			if c := dfs(k); c != nil {
				return c, nil
			}
		}
	}
	return nil, nil
}

// InferredEdge 表示一条推断出的生成器依赖边。
type InferredEdge struct {
	Generator string `json:"generator"`
	Output    string `json:"output"`
}

// InferGeneratorEdges 为已声明（Declared）生成映射推断生成器依赖边。
// 边方向：output -> generator（输出依赖生成器，生成器变更可沿边反向传播
// 失效生成输出）。仅显式声明的映射推断边——未声明映射代表构建系统缺失该边，
// 不推断，留给 MissingGenEdges 定位为首个缺失生成器边。
func InferGeneratorEdges(genMappings []*model.GenMapping) []InferredEdge {
	out := make([]InferredEdge, 0, len(genMappings))
	for _, m := range genMappings {
		if m.Declared {
			out = append(out, InferredEdge{Generator: m.Generator, Output: m.Output})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Generator == out[j].Generator {
			return out[i].Output < out[j].Output
		}
		return out[i].Generator < out[j].Generator
	})
	return out
}
