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

// TestDetectCycleReportsImplicitGeneratorLoop 断言隐式（未声明）生成器链成环同样被检出。
// 未声明映射不得绕过循环校验。
func TestDetectCycleReportsImplicitGeneratorLoop(t *testing.T) {
	cycle, err := DetectCycle([]*model.GenMapping{
		{Generator: "gen/a", Output: "gen/b", Declared: false},
		{Generator: "gen/b", Output: "gen/a", Declared: false},
	})
	if err != nil {
		t.Fatalf("DetectCycle() error = %v", err)
	}
	if len(cycle) == 0 {
		t.Fatalf("DetectCycle() = nil, want implicit generator loop detected")
	}
	// 环路径首尾应相同，确认成环。
	if cycle[0] != cycle[len(cycle)-1] {
		t.Fatalf("DetectCycle() = %#v, want closed cycle", cycle)
	}
}

// TestDetectCycleMixedDeclaredImplicitLoop 断言声明与未声明映射混合成环亦被检出。
func TestDetectCycleMixedDeclaredImplicitLoop(t *testing.T) {
	cycle, err := DetectCycle([]*model.GenMapping{
		{Generator: "gen/a", Output: "gen/b", Declared: true},
		{Generator: "gen/b", Output: "gen/c", Declared: false},
		{Generator: "gen/c", Output: "gen/a", Declared: false},
	})
	if err != nil {
		t.Fatalf("DetectCycle() error = %v", err)
	}
	if len(cycle) == 0 {
		t.Fatalf("DetectCycle() = nil, want mixed declared/implicit loop detected")
	}
}
