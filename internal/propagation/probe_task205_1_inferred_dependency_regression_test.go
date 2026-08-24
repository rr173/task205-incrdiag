package propagation

import (
	"testing"

	"task205-incrdiag/internal/model"
)

func TestBug01_InferredGeneratorDependencyPropagates(t *testing.T) {
	base := []*model.FileEntry{
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
	}
	head := []*model.FileEntry{
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
	}
	an, err := Analyze(base, head, []*model.DepEdge{{
		From: "gen/expanded.c", To: "gen/macros.inc", Kind: model.EdgeInferred, State: model.EdgeActive,
	}}, []*model.GenMapping{{
		Output: "gen/expanded.c", Generator: "gen/macros.inc", Declared: true,
	}})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}
	if len(an.Invalidated) != 2 || an.Invalidated[1] != "gen/expanded.c" {
		t.Fatalf("invalidated = %#v, want generator and generated output", an.Invalidated)
	}
}
