package service_test

import (
	"strings"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
)

func TestBug06_StatsCountGeneratedMappings(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil { t.Fatalf("store.Open() error = %v", err) }
	defer db.Close()
	svc := service.New(db)
	snap, err := svc.Snapshots.Create("stats")
	if err != nil { t.Fatalf("Create() error = %v", err) }
	digest := strings.Repeat("a", 64)
	for _, f := range []*model.FileEntry{
		{Path: "gen/macros.inc", Kind: model.FileSource, Digest: digest},
		{Path: "gen/expanded.c", Kind: model.FileGenerated, Digest: digest},
	} {
		if err := svc.Snapshots.AddFile(snap.ID, f); err != nil { t.Fatalf("AddFile() error = %v", err) }
	}
	if err := svc.Snapshots.AddGenMapping(snap.ID, &model.GenMapping{Output: "gen/expanded.c", Generator: "gen/macros.inc", Declared: true}); err != nil { t.Fatalf("AddGenMapping() error = %v", err) }
	stats, err := svc.Stats()
	if err != nil { t.Fatalf("Stats() error = %v", err) }
	if stats.GenMappings != 1 { t.Fatalf("GenMappings = %d, want 1", stats.GenMappings) }
}
