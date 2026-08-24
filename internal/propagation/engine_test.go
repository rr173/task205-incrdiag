package propagation

import (
	"testing"

	"task205-incrdiag/internal/model"
)

func dig(s string) string {
	// 测试用伪摘要：定长 64 字符。
	if len(s) >= 64 {
		return s[:64]
	}
	out := make([]byte, 64)
	copy(out, s)
	for i := len(s); i < 64; i++ {
		out[i] = '0'
	}
	return string(out)
}

func TestCompareSnapshots(t *testing.T) {
	base := []*model.FileEntry{
		{Path: "a.go", Digest: dig("a1")},
		{Path: "b.go", Digest: dig("b1")},
		{Path: "c.go", Digest: dig("c1")},
	}
	head := []*model.FileEntry{
		{Path: "a.go", Digest: dig("a2")}, // 变更
		{Path: "b.go", Digest: dig("b1")}, // 未变
		{Path: "d.go", Digest: dig("d1")}, // 新增
	}
	d := CompareSnapshots(base, head)
	if d.SameCount != 1 {
		t.Fatalf("expected 1 same, got %d", d.SameCount)
	}
	if len(d.Changed) != 2 {
		t.Fatalf("expected 2 changed, got %d", len(d.Changed))
	}
	if len(d.Missing) != 1 || d.Missing[0] != "c.go" {
		t.Fatalf("expected missing c.go, got %v", d.Missing)
	}
}

func TestAnalyzeFindsMissingGenEdge(t *testing.T) {
	base := []*model.FileEntry{
		{Path: "src/main.c", Kind: model.FileSource, Digest: dig("m1")},
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: dig("g1")},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: dig("e1")},
	}
	head := []*model.FileEntry{
		{Path: "src/main.c", Kind: model.FileSource, Digest: dig("m1")},
		// macros.inc 变更，但 expanded.c 未重新生成（构建未重跑）
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: dig("g2")},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: dig("e1")},
	}
	edges := []*model.DepEdge{
		{From: "src/main.c", To: "gen/expanded.c", Kind: model.EdgeDeclared, State: model.EdgeActive},
	}
	// 生成映射存在但未声明。
	gens := []*model.GenMapping{
		{Output: "gen/expanded.c", Generator: "gen/macros.inc", Declared: false},
	}
	an, err := Analyze(base, head, edges, gens)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if an.ChangedCount != 1 {
		t.Fatalf("expected 1 changed (macros.inc), got %d", an.ChangedCount)
	}
	if len(an.MissingGen) != 1 {
		t.Fatalf("expected 1 missing gen, got %d", len(an.MissingGen))
	}
	if an.FirstGap == nil || an.FirstGap.Output != "gen/expanded.c" || an.FirstGap.Generator != "gen/macros.inc" {
		t.Fatalf("wrong first gap: %+v", an.FirstGap)
	}
	// main.c 依赖 expanded.c，expanded.c 依赖 macros.inc（推断边），
	// 但本场景无 inferred 边，因此 invalidated 应只有 macros.inc 自己。
	if an.InvalidatedCount != 1 {
		t.Fatalf("expected 1 invalidated, got %d", an.InvalidatedCount)
	}
}

func TestAnalyzePropagatesInvalidation(t *testing.T) {
	base := []*model.FileEntry{
		{Path: "main.go", Digest: dig("m1")},
		{Path: "util.go", Digest: dig("u1")},
	}
	head := []*model.FileEntry{
		{Path: "main.go", Digest: dig("m1")},
		{Path: "util.go", Digest: dig("u2")}, // 变更
	}
	edges := []*model.DepEdge{
		{From: "main.go", To: "util.go", Kind: model.EdgeDeclared, State: model.EdgeActive},
	}
	an, err := Analyze(base, head, edges, nil)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	// util.go 变更 -> main.go 依赖它 -> invalidated（hop=1）
	found := false
	for _, p := range an.Paths {
		if p.Path == "main.go" && p.Kind == "invalidated" && p.Hop == 1 && p.Via == "util.go" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected main.go invalidated via util.go, paths=%+v", an.Paths)
	}
}

func TestAnalyzeDeclaredMappingNoGap(t *testing.T) {
	base := []*model.FileEntry{
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: dig("g1")},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: dig("e1")},
	}
	head := []*model.FileEntry{
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: dig("g2")},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: dig("e2")}, // 已重新生成
	}
	gens := []*model.GenMapping{
		{Output: "gen/expanded.c", Generator: "gen/macros.inc", Declared: true},
	}
	edges := []*model.DepEdge{
		// 显式推断边，方向 output -> generator（输出依赖生成器）。
		{From: "gen/expanded.c", To: "gen/macros.inc", Kind: model.EdgeInferred, State: model.EdgeActive},
	}
	an, err := Analyze(base, head, edges, gens)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(an.MissingGen) != 0 {
		t.Fatalf("expected no missing gen, got %d", len(an.MissingGen))
	}
	if an.FirstGap != nil {
		t.Fatalf("expected no first gap, got %+v", an.FirstGap)
	}
}

func TestAnalyzePropagatesAlongInferredGenEdge(t *testing.T) {
	// 生成器变更 -> 沿推断边（output -> generator）反向传播失效生成输出，
	// 再沿 declared 边失效依赖该输出的下游文件。
	base := []*model.FileEntry{
		{Path: "src/main.c", Kind: model.FileSource, Digest: dig("m1")},
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: dig("g1")},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: dig("e1")},
	}
	head := []*model.FileEntry{
		{Path: "src/main.c", Kind: model.FileSource, Digest: dig("m1")},     // 未变
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: dig("g2")},  // 生成器变更
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: dig("e1")}, // 未变，仅由传播失效
	}
	edges := []*model.DepEdge{
		{From: "src/main.c", To: "gen/expanded.c", Kind: model.EdgeDeclared, State: model.EdgeActive},
	}
	// 已声明生成映射 -> 推断边 expanded.c -> macros.inc 参与传播，无缺口。
	gens := []*model.GenMapping{
		{Output: "gen/expanded.c", Generator: "gen/macros.inc", Declared: true},
	}
	an, err := Analyze(base, head, edges, gens)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if len(an.MissingGen) != 0 || an.FirstGap != nil {
		t.Fatalf("expected no gap for declared mapping, got missing=%d first=%+v",
			len(an.MissingGen), an.FirstGap)
	}
	// macros.inc(hop0) -> expanded.c(hop1 via 推断边) -> main.c(hop2 via declared 边)
	hops := make(map[string]int)
	vias := make(map[string]string)
	for _, p := range an.Paths {
		hops[p.Path] = p.Hop
		vias[p.Path] = p.Via
	}
	if hops["gen/macros.inc"] != 0 {
		t.Fatalf("expected gen/macros.inc at hop 0, got %d", hops["gen/macros.inc"])
	}
	if hops["gen/expanded.c"] != 1 || vias["gen/expanded.c"] != "gen/macros.inc" {
		t.Fatalf("expected gen/expanded.c at hop 1 via gen/macros.inc, got hop=%d via=%q",
			hops["gen/expanded.c"], vias["gen/expanded.c"])
	}
	if hops["src/main.c"] != 2 || vias["src/main.c"] != "gen/expanded.c" {
		t.Fatalf("expected src/main.c at hop 2 via gen/expanded.c, got hop=%d via=%q",
			hops["src/main.c"], vias["src/main.c"])
	}
}

func TestAnalyzeUndeclaredMappingDoesNotPropagateThroughOutput(t *testing.T) {
	// 未声明生成映射 -> 无推断边，生成器变更不传播至生成输出；
	// 仅生成器自身失效，缺口定位为 expanded.c <- macros.inc。
	base := []*model.FileEntry{
		{Path: "src/main.c", Kind: model.FileSource, Digest: dig("m1")},
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: dig("g1")},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: dig("e1")},
	}
	head := []*model.FileEntry{
		{Path: "src/main.c", Kind: model.FileSource, Digest: dig("m1")},
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: dig("g2")},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: dig("e1")},
	}
	edges := []*model.DepEdge{
		{From: "src/main.c", To: "gen/expanded.c", Kind: model.EdgeDeclared, State: model.EdgeActive},
	}
	gens := []*model.GenMapping{
		{Output: "gen/expanded.c", Generator: "gen/macros.inc", Declared: false},
	}
	an, err := Analyze(base, head, edges, gens)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if an.InvalidatedCount != 1 {
		t.Fatalf("expected 1 invalidated (gen/macros.inc only), got %d: %+v",
			an.InvalidatedCount, an.Paths)
	}
	if len(an.MissingGen) != 1 || an.FirstGap == nil ||
		an.FirstGap.Output != "gen/expanded.c" || an.FirstGap.Generator != "gen/macros.inc" {
		t.Fatalf("expected gap expanded.c <- macros.inc, got missing=%d first=%+v",
			len(an.MissingGen), an.FirstGap)
	}
}
