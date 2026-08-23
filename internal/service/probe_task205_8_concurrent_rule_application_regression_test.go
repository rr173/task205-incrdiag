package service_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
)

func TestBug08_ConcurrentRuleApplicationHasNoSharedScratchRace(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil { t.Fatalf("store.Open() error = %v", err) }
	defer db.Close()
	svc := service.New(db)
	rule, err := svc.Rules.Create(&model.Rule{Name: "generated-c", GeneratorPattern: "gen/source.inc", OutputPattern: "gen/*.c"})
	if err != nil { t.Fatalf("Create rule error = %v", err) }
	if _, err := svc.Rules.Publish(rule.ID); err != nil { t.Fatalf("Publish() error = %v", err) }
	digest := strings.Repeat("a", 64)
	ids := make([]int64, 20)
	for i := range ids {
		snap, createErr := svc.Snapshots.Create(fmt.Sprintf("parallel-%d", i))
		if createErr != nil { t.Fatalf("Create snapshot error = %v", createErr) }
		if addErr := svc.Snapshots.AddFile(snap.ID, &model.FileEntry{Path: "gen/output.c", Kind: model.FileGenerated, Digest: digest}); addErr != nil { t.Fatalf("AddFile() error = %v", addErr) }
		ids[i] = snap.ID
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(snapshotID int64) {
			defer wg.Done()
			<-start
			if _, err := svc.ApplyRulesToSnapshot(snapshotID); err != nil { t.Errorf("ApplyRulesToSnapshot() error = %v", err) }
		}(id)
	}
	close(start)
	wg.Wait()
}
