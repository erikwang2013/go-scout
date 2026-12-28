package scout

import (
	"context"
	"testing"
)

// NewSearchable must tolerate a nil config like NewSearchableWith does.
func TestNewSearchableNilConfig(t *testing.T) {
	sr := NewSearchable(testModel{}, nil, &stubEngine{}, nil)
	if sr.Config() == nil {
		t.Fatal("Config() is nil; expected defaults")
	}
	if sr.Queue() == nil || sr.Events() == nil || sr.Observer() == nil {
		t.Fatal("Searchable wiring incomplete with nil config")
	}
}

type chunkModel struct {
	ID int
	OK bool
}

func (m chunkModel) ScoutKey() any            { return m.ID }
func (m chunkModel) TableName() string        { return "chunks" }
func (m chunkModel) ShouldBeSearchable() bool { return m.OK }
func (m chunkModel) ToSearchableArray() map[string]any {
	return map[string]any{"id": m.ID}
}

// MakeAllSearchable chunks by input size, filters each chunk with
// ShouldBeSearchable, and publishes one ModelsImported event per chunk.
func TestMakeAllSearchableChunksAndFilters(t *testing.T) {
	src := NewMemorySource(
		chunkModel{ID: 1, OK: false},
		chunkModel{ID: 2, OK: true},
		chunkModel{ID: 3, OK: false},
		chunkModel{ID: 4, OK: true},
		chunkModel{ID: 5, OK: false},
	)
	eng := &stubEngine{}
	sr := NewSearchable(chunkModel{}, src, eng, nil)
	var eventSizes []int
	sr.Events().Subscribe(EventModelsImported, func(ev any) {
		mi := ev.(*ModelsImported)
		eventSizes = append(eventSizes, len(mi.Models))
	})

	if err := sr.MakeAllSearchable(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	if len(eventSizes) != 3 || eventSizes[0] != 2 || eventSizes[1] != 2 || eventSizes[2] != 1 {
		t.Errorf("event chunk sizes = %v, want [2 2 1]", eventSizes)
	}
	if len(eng.updates) != 2 {
		t.Fatalf("updates = %d, want 2 (chunk with no searchable models is skipped)", len(eng.updates))
	}
	if len(eng.updates[0]) != 1 || eng.updates[0][0].ScoutKey() != 2 {
		t.Errorf("update 0 = %v, want just key 2", eng.updates[0])
	}
	if len(eng.updates[1]) != 1 || eng.updates[1][0].ScoutKey() != 4 {
		t.Errorf("update 1 = %v, want just key 4", eng.updates[1])
	}
}

func TestWithoutSyncingToSearchRestoresSyncing(t *testing.T) {
	sr := NewSearchable(testModel{}, nil, &stubEngine{}, nil)
	class := classOf(testModel{})
	sr.DisableSearchSyncing()
	if err := sr.WithoutSyncingToSearch(func() error {
		if !sr.Observer().SyncingDisabledFor(class) {
			t.Error("sync should stay disabled inside WithoutSyncingToSearch")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if sr.Observer().SyncingDisabledFor(class) {
		t.Error("sync was not re-enabled after WithoutSyncingToSearch")
	}
}
