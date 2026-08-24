package diagnosis

import (
	"testing"
	"time"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/store"
)

const digestA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const digestB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

// finalize 将快照置为 comparable，绕过 service 校验以便构造最小用例。
func finalize(snaps *store.SnapshotStore, id int64) {
	tm := time.Now()
	_ = snaps.UpdateSnapshotStatus(id, model.SnapshotComparable, &tm, nil)
}

func newService() (*Service, *store.SnapshotStore, *store.DiagnosisStore, *store.DB, func()) {
	db, err := store.Open(":memory:")
	if err != nil {
		panic(err)
	}
	snaps := store.NewSnapshotStore(db.Handle)
	diags := store.NewDiagnosisStore(db.Handle)
	return NewService(diags, snaps), snaps, diags, db, func() { _ = db.Close() }
}

func makeGapFoundDiag(t *testing.T, svc *Service, snaps *store.SnapshotStore) *model.Diagnosis {
	t.Helper()
	base, _ := snaps.CreateSnapshot("base")
	head, _ := snaps.CreateSnapshot("head")
	_ = snaps.AddFile(base.ID, &model.FileEntry{Path: "gen.inc", Kind: model.FileSource, Digest: digestA, Size: 1})
	_ = snaps.AddFile(head.ID, &model.FileEntry{Path: "gen.inc", Kind: model.FileSource, Digest: digestB, Size: 1}) // 变更
	_ = snaps.AddFile(base.ID, &model.FileEntry{Path: "out.c", Kind: model.FileGenerated, Digest: digestA, Size: 1})
	_ = snaps.AddFile(head.ID, &model.FileEntry{Path: "out.c", Kind: model.FileGenerated, Digest: digestA, Size: 1})
	_ = snaps.AddGenMapping(head.ID, &model.GenMapping{Output: "out.c", Generator: "gen.inc", Declared: false})
	finalize(snaps, base.ID)
	finalize(snaps, head.ID)
	d, err := svc.Create(base.ID, head.ID)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, _, err := svc.Run(d.ID); err != nil {
		t.Fatalf("run: %v", err)
	}
	got, _ := svc.Get(d.ID)
	if got.Status != model.DiagGapFound {
		t.Fatalf("expected gap_found, got %s", got.Status)
	}
	return got
}

func TestExplainRejectedWhilePending(t *testing.T) {
	svc, snaps, _, _, cleanup := newService()
	defer cleanup()
	base, _ := snaps.CreateSnapshot("base")
	head, _ := snaps.CreateSnapshot("head")
	finalize(snaps, base.ID)
	finalize(snaps, head.ID)
	d, err := svc.Create(base.ID, head.ID)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if d.Status != model.DiagPending {
		t.Fatalf("expected pending, got %s", d.Status)
	}
	// 未分析（pending）的诊断不应进入解释状态
	if _, err := svc.Explain(d.ID, "some explanation"); err == nil {
		t.Fatal("expected error explaining a pending diagnosis")
	}
	got, _ := svc.Get(d.ID)
	if got.Status != model.DiagPending {
		t.Fatalf("pending diagnosis was mutated to %s", got.Status)
	}
}

func TestExplainAllowedAfterGapFound(t *testing.T) {
	svc, snaps, _, _, cleanup := newService()
	defer cleanup()
	d := makeGapFoundDiag(t, svc, snaps)
	if _, err := svc.Explain(d.ID, "ok"); err != nil {
		t.Fatalf("expected explain to succeed on gap_found, got %v", err)
	}
	got, _ := svc.Get(d.ID)
	if got.Status != model.DiagExplained {
		t.Fatalf("expected explained, got %s", got.Status)
	}
}

func TestExplainRejectedWhenAlreadyExplained(t *testing.T) {
	svc, snaps, _, _, cleanup := newService()
	defer cleanup()
	d := makeGapFoundDiag(t, svc, snaps)
	if _, err := svc.Explain(d.ID, "first"); err != nil {
		t.Fatalf("explain #1: %v", err)
	}
	// 已 explained 的诊断不能再次解释
	if _, err := svc.Explain(d.ID, "second"); err == nil {
		t.Fatal("expected error re-explaining an explained diagnosis")
	}
	got, _ := svc.Get(d.ID)
	if got.Explanation != "first" {
		t.Fatalf("explanation should remain first, got %q", got.Explanation)
	}
}
