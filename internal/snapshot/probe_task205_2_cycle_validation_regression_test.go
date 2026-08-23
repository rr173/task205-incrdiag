package snapshot

import (
	"strings"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/store"
)

func TestBug02_UndeclaredGeneratorCycleIsRejected(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	svc := NewService(store.NewSnapshotStore(db.Handle))
	snap, err := svc.Create("cyclic-generators")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	digest := strings.Repeat("a", 64)
	for _, path := range []string{"gen/a", "gen/b"} {
		if err := svc.AddFile(snap.ID, &model.FileEntry{Path: path, Kind: model.FileGenerated, Digest: digest}); err != nil {
			t.Fatalf("AddFile(%s) error = %v", path, err)
		}
	}
	for _, mapping := range []*model.GenMapping{
		{Output: "gen/b", Generator: "gen/a", Declared: false},
		{Output: "gen/a", Generator: "gen/b", Declared: false},
	} {
		if err := svc.AddGenMapping(snap.ID, mapping); err != nil {
			t.Fatalf("AddGenMapping() error = %v", err)
		}
	}
	if _, err := svc.Finalize(snap.ID); err == nil || !strings.Contains(err.Error(), "cycle detected") {
		t.Fatalf("Finalize() error = %v, want cycle detected", err)
	}
}
