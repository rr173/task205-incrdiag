package service_test

import (
	"strings"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
)

func TestBug03_PublishedRuleUpgradesExistingMapping(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	svc := service.New(db)
	snap, err := svc.Snapshots.Create("rule-upgrade")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	digest := strings.Repeat("a", 64)
	for _, file := range []*model.FileEntry{
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: digest},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: digest},
	} {
		if err := svc.Snapshots.AddFile(snap.ID, file); err != nil {
			t.Fatalf("AddFile() error = %v", err)
		}
	}
	if err := svc.Snapshots.AddGenMapping(snap.ID, &model.GenMapping{Output: "gen/expanded.c", Generator: "gen/macros.inc", Declared: false}); err != nil {
		t.Fatalf("AddGenMapping() error = %v", err)
	}
	rule, err := svc.Rules.Create(&model.Rule{Name: "macros-to-c", GeneratorPattern: "gen/macros.inc", OutputPattern: "gen/expanded.c"})
	if err != nil {
		t.Fatalf("Create rule error = %v", err)
	}
	if _, err := svc.Rules.Publish(rule.ID); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if n, err := svc.ApplyRulesToSnapshot(snap.ID); err != nil || n != 1 {
		t.Fatalf("ApplyRulesToSnapshot() = (%d, %v), want (1, nil)", n, err)
	}
	mappings, err := svc.Snapshots.GenMappings(snap.ID)
	if err != nil {
		t.Fatalf("GenMappings() error = %v", err)
	}
	if len(mappings) != 1 || !mappings[0].Declared {
		t.Fatalf("mappings = %#v, want one declared mapping", mappings)
	}
	edges, err := svc.Snapshots.Edges(snap.ID)
	if err != nil {
		t.Fatalf("Edges() error = %v", err)
	}
	if len(edges) != 1 || edges[0].Kind != model.EdgeInferred {
		t.Fatalf("edges = %#v, want one inferred edge", edges)
	}
}
