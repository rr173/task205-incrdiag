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
