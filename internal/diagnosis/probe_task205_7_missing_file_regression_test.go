package diagnosis_test

import (
	"strings"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
)

func TestBug07_MissingFileStillInvalidatesDependents(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil { t.Fatalf("store.Open() error = %v", err) }
	defer db.Close()
	svc := service.New(db)
	base, err := svc.Snapshots.Create("base")
	if err != nil { t.Fatalf("Create base error = %v", err) }
	if err := svc.Snapshots.AddFile(base.ID, &model.FileEntry{Path: "src/removed.c", Kind: model.FileSource, Digest: strings.Repeat("a", 64)}); err != nil { t.Fatalf("AddFile() error = %v", err) }
	head, err := svc.Snapshots.Create("head")
	if err != nil { t.Fatalf("Create head error = %v", err) }
	d, err := svc.Diagnosis.Create(base.ID, head.ID)
	if err != nil { t.Fatalf("Create diagnosis error = %v", err) }
	updated, analysis, err := svc.RunDiagnosis(d.ID)
	if err != nil { t.Fatalf("RunDiagnosis() error = %v", err) }
	if len(analysis.MissingGen) != 0 || analysis.InvalidatedCount != 1 || updated.Invalidated != 1 {
		t.Fatalf("analysis=(missing=%d invalidated=%d), stored invalidated=%d; want missing event invalidated once", len(analysis.MissingGen), analysis.InvalidatedCount, updated.Invalidated)
	}
}
