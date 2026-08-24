package service_test

import (
	"errors"
	"strings"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
)

func TestBug10_ArchivedSnapshotRejectsRuleApplication(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()
	svc := service.New(db)
	digest := strings.Repeat("b", 64)
	snap, err := svc.Snapshots.Create("archived-head")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	for _, file := range []*model.FileEntry{
		{Path: "gen/build.sh", Kind: model.FileSource, Digest: digest},
		{Path: "build/out.c", Kind: model.FileGenerated, Digest: digest},
	} {
		if err := svc.Snapshots.AddFile(snap.ID, file); err != nil {
			t.Fatalf("AddFile(%s) error = %v", file.Path, err)
		}
	}
	if _, err := svc.Snapshots.Finalize(snap.ID); err != nil {
		t.Fatalf("Finalize() error = %v", err)
	}
	if _, err := svc.Snapshots.Archive(snap.ID); err != nil {
		t.Fatalf("Archive() error = %v", err)
	}
	rule, err := svc.Rules.Create(&model.Rule{
		Name:             "archived-rule",
		GeneratorPattern: "gen/build.sh",
		OutputPattern:    "build/*.c",
	})
	if err != nil {
		t.Fatalf("Create rule error = %v", err)
	}
	if _, err := svc.Rules.Publish(rule.ID); err != nil {
		t.Fatalf("Publish rule error = %v", err)
	}

	if _, err := svc.ApplyRulesToSnapshot(snap.ID); !errors.Is(err, model.ErrArchived) {
		t.Fatalf("ApplyRulesToSnapshot() error = %v, want ErrArchived", err)
	}
	mappings, err := svc.Snapshots.GenMappings(snap.ID)
	if err != nil {
		t.Fatalf("GenMappings() error = %v", err)
	}
	if len(mappings) != 0 {
		t.Fatalf("archived snapshot gained %d generated mappings", len(mappings))
	}
	edges, err := svc.Snapshots.Edges(snap.ID)
	if err != nil {
		t.Fatalf("Edges() error = %v", err)
	}
	if len(edges) != 0 {
		t.Fatalf("archived snapshot gained %d dependency edges", len(edges))
	}
}
