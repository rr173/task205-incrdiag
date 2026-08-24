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

// TestFinalizeRejectsImplicitGeneratorLoop 断言隐式（未声明）生成器链成环时，
// 快照定稿必须被拒绝——未声明映射不得绕过生成器循环校验。
func TestFinalizeRejectsImplicitGeneratorLoop(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	svc := NewService(store.NewSnapshotStore(db.Handle))
	snap, err := svc.Create("implicit-loop")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	d := strings.Repeat("a", 64)
	for _, p := range []string{"gen/a", "gen/b"} {
		if err := svc.AddFile(snap.ID, &model.FileEntry{
			Path: p, Kind: model.FileGenerated, Digest: d, Size: 1,
		}); err != nil {
			t.Fatalf("AddFile(%s) error = %v", p, err)
		}
	}
	// 两条未声明映射形成生成器链成环：gen/a -> gen/b -> gen/a。
	for _, m := range []*model.GenMapping{
		{Output: "gen/b", Generator: "gen/a", Declared: false},
		{Output: "gen/a", Generator: "gen/b", Declared: false},
	} {
		if err := svc.AddGenMapping(snap.ID, m); err != nil {
			t.Fatalf("AddGenMapping() error = %v", err)
		}
	}

	finalized, err := svc.Finalize(snap.ID)
	if err == nil {
		t.Fatalf("Finalize() = %+v, want cycle rejection for implicit generator loop", finalized)
	}
	if !strings.Contains(err.Error(), "circular generator chain") {
		t.Fatalf("Finalize() error = %v, want circular generator chain error", err)
	}
	// 被拒绝后快照应仍处于 receiving，未推进到 comparable。
	got, _ := svc.Get(snap.ID)
	if got.Status != model.SnapshotReceiving {
		t.Fatalf("snapshot status = %s, want receiving after cycle rejection", got.Status)
	}
}

// TestFinalizeAllowsUndeclaredMappingWithoutCycle 断言未声明但不成环的生成映射
// 仍可正常定稿（这是诊断"首个缺失生成器边"场景的合法前提）。
func TestFinalizeAllowsUndeclaredMappingWithoutCycle(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	svc := NewService(store.NewSnapshotStore(db.Handle))
	snap, err := svc.Create("undeclared-ok")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	d := strings.Repeat("a", 64)
	for _, p := range []string{"gen/macros.inc", "gen/expanded.c"} {
		if err := svc.AddFile(snap.ID, &model.FileEntry{
			Path: p, Kind: model.FileGenerated, Digest: d, Size: 1,
		}); err != nil {
			t.Fatalf("AddFile(%s) error = %v", p, err)
		}
	}
	if err := svc.AddGenMapping(snap.ID, &model.GenMapping{
		Output: "gen/expanded.c", Generator: "gen/macros.inc", Declared: false,
	}); err != nil {
		t.Fatalf("AddGenMapping() error = %v", err)
	}

	finalized, err := svc.Finalize(snap.ID)
	if err != nil {
		t.Fatalf("Finalize() error = %v, want success for single undeclared mapping", err)
	}
	if finalized.Status != model.SnapshotComparable {
		t.Fatalf("snapshot status = %s, want comparable", finalized.Status)
	}
}
