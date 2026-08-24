package graph

import (
	"reflect"
	"testing"

	"task205-incrdiag/internal/model"
)

func TestReversePropagateReturnsStableHops(t *testing.T) {
	files := []*model.FileEntry{
		{Path: "src/main.c", Kind: model.FileSource},
		{Path: "src/util.h", Kind: model.FileSource},
		{Path: "gen/macros.inc", Kind: model.FileSource},
	}
	edges := []*model.DepEdge{
		{From: "src/main.c", To: "src/util.h", State: model.EdgeActive},
		{From: "src/util.h", To: "gen/macros.inc", State: model.EdgeActive},
	}

	g, err := New(files, edges)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	got := g.ReversePropagate([]string{"gen/macros.inc"})
	want := map[string]int{
		"gen/macros.inc": 0,
		"src/util.h":     1,
		"src/main.c":     2,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReversePropagate() = %#v, want %#v", got, want)
	}
}

func TestDetectCycleReportsGeneratorLoop(t *testing.T) {
	cycle, err := DetectCycle([]*model.GenMapping{
		{Generator: "gen/a", Output: "gen/b"},
		{Generator: "gen/b", Output: "gen/a"},
	})
	if err != nil {
		t.Fatalf("DetectCycle() error = %v", err)
	}
	if !reflect.DeepEqual(cycle, []string{"gen/a", "gen/b", "gen/a"}) {
		t.Fatalf("DetectCycle() = %#v, want generator loop", cycle)
	}
}

func TestReversePropagateTraversesInferredGenEdge(t *testing.T) {
	// 推断边 output -> generator 应参与反向传播，
	// 使生成器变更可沿边失效生成输出及其下游文件。
	files := []*model.FileEntry{
		{Path: "src/main.c", Kind: model.FileSource},
		{Path: "gen/macros.inc", Kind: model.FileSource},
		{Path: "gen/expanded.c", Kind: model.FileGenerated},
	}
	edges := []*model.DepEdge{
		{From: "src/main.c", To: "gen/expanded.c", Kind: model.EdgeDeclared, State: model.EdgeActive},
		{From: "gen/expanded.c", To: "gen/macros.inc", Kind: model.EdgeInferred, State: model.EdgeActive},
	}
	g, err := New(files, edges)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	// inferred 边必须进入图，而非被丢弃。
	var hasInferred bool
	for _, e := range g.Edges {
		if e.Kind == model.EdgeInferred {
			hasInferred = true
		}
	}
	if !hasInferred {
		t.Fatalf("expected inferred edge to be included in graph, edges=%+v", g.Edges)
	}
	got := g.ReversePropagate([]string{"gen/macros.inc"})
	want := map[string]int{
		"gen/macros.inc": 0,
		"gen/expanded.c": 1,
		"src/main.c":     2,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReversePropagate() = %#v, want %#v", got, want)
	}
}

func TestInferGeneratorEdgesOnlyForDeclared(t *testing.T) {
	got := InferGeneratorEdges([]*model.GenMapping{
		{Output: "gen/out.c", Generator: "gen/a.inc", Declared: true},
		{Output: "gen/other.c", Generator: "gen/b.inc", Declared: false},
	})
	if len(got) != 1 {
		t.Fatalf("expected 1 inferred edge for declared mapping, got %d", len(got))
	}
	if got[0].Output != "gen/out.c" || got[0].Generator != "gen/a.inc" {
		t.Fatalf("wrong inferred edge: %+v", got[0])
	}
}
