package diagnosis_test

import (
	"strings"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
)

func TestBug09_NoGapDiagnosisDoesNotPanic(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()
	svc := service.New(db)
	digest := strings.Repeat("a", 64)
	var ids []int64
	for _, name := range []string{"base", "head"} {
		snap, createErr := svc.Snapshots.Create(name)
		if createErr != nil {
			t.Fatalf("Create() error = %v", createErr)
		}
		if addErr := svc.Snapshots.AddFile(snap.ID, &model.FileEntry{Path: "main.c", Kind: model.FileSource, Digest: digest}); addErr != nil {
			t.Fatalf("AddFile() error = %v", addErr)
		}
		ids = append(ids, snap.ID)
	}
	d, err := svc.Diagnosis.Create(ids[0], ids[1])
	if err != nil {
		t.Fatalf("Create diagnosis error = %v", err)
	}
	updated, _, err := svc.RunDiagnosis(d.ID)
	if err != nil {
		t.Fatalf("RunDiagnosis() error = %v", err)
	}
	if updated.Status != model.DiagExplained {
		t.Fatalf("status = %s, want explained", updated.Status)
	}
}
