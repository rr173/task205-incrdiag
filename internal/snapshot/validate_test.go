package snapshot

import (
	"strings"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/store"
)

func TestValidateDigestShapeAcceptsOnlySha256Hex(t *testing.T) {
	valid := strings.Repeat("a9", 32)
	for _, digest := range []string{valid, strings.ToUpper(valid)} {
		if !ValidateDigestShape(digest) {
			t.Errorf("ValidateDigestShape(%q) = false, want true", digest)
		}
	}
	for _, digest := range []string{"", strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("g", 64)} {
		if ValidateDigestShape(digest) {
			t.Errorf("ValidateDigestShape(%q) = true, want false", digest)
		}
	}
}

func TestValidateFinalizeRejectsEmptySnapshot(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	svc := NewService(store.NewSnapshotStore(db.Handle))
	snap, err := svc.Create("empty")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := svc.ValidateFinalize(snap.ID); err == nil || !strings.Contains(err.Error(), "has no files") {
		t.Fatalf("ValidateFinalize() error = %v, want empty snapshot error", err)
	}
}

func TestFileValidationRejectsUnknownKind(t *testing.T) {
	err := (&model.FileEntry{Path: "main.c", Kind: model.FileKind("artifact"), Digest: strings.Repeat("a", 64)}).Validate()
	if err == nil || !strings.Contains(err.Error(), "file kind") {
		t.Fatalf("FileEntry.Validate() error = %v, want unknown kind error", err)
	}
}
