package diagnosis_test

import (
	"strings"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
)

func TestBug05_PendingDiagnosisCannotBeExplained(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil { t.Fatalf("store.Open() error = %v", err) }
	defer db.Close()
	svc := service.New(db)
	digest := strings.Repeat("a", 64)
	var ids []int64
	for _, name := range []string{"base", "head"} {
		snap, createErr := svc.Snapshots.Create(name)
		if createErr != nil { t.Fatalf("Create() error = %v", createErr) }
		if addErr := svc.Snapshots.AddFile(snap.ID, &model.FileEntry{Path: name + ".c", Kind: model.FileSource, Digest: digest}); addErr != nil { t.Fatalf("AddFile() error = %v", addErr) }
		ids = append(ids, snap.ID)
	}
	d, err := svc.Diagnosis.Create(ids[0], ids[1])
	if err != nil { t.Fatalf("Create diagnosis error = %v", err) }
	if _, err := svc.Diagnosis.Explain(d.ID, "premature"); err == nil || !strings.Contains(err.Error(), "bad state") {
		t.Fatalf("Explain() error = %v, want bad state conflict", err)
	}
}
