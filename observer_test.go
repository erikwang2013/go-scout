package scout

import (
	"context"
	"testing"
	"time"
)

type softTestModel struct {
	ID      int
	trashed bool
}

func (m softTestModel) ScoutKey() any            { return m.ID }
func (m softTestModel) TableName() string        { return "softs" }
func (m softTestModel) ShouldBeSearchable() bool { return true }
func (m softTestModel) ToSearchableArray() map[string]any {
	return map[string]any{"id": m.ID}
}
func (m softTestModel) Trashed() bool         { return m.trashed }
func (m softTestModel) DeletedAt() *time.Time { return nil }

// WhileForcingUpdate must clear forceSaving even when fn panics.
func TestWhileForcingUpdateResetsOnPanic(t *testing.T) {
	o := NewModelObserver(nil, nil, nil)
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic to propagate")
			}
			if o.isForceSaving() {
				t.Error("forceSaving stayed true after panic")
			}
		}()
		_ = o.WhileForcingUpdate(func() error { panic("boom") })
	}()
}

func TestObserverSoftDeleteReindexesTrashedModel(t *testing.T) {
	t.Setenv("SCOUT_SOFT_DELETE", "1")
	cfg := DefaultConfig()
	var indexed, unindexed int
	o := NewModelObserver(cfg,
		func(context.Context, ScoutModel) error { indexed++; return nil },
		func(context.Context, ScoutModel) error { unindexed++; return nil },
	)
	m := softTestModel{ID: 1, trashed: true}
	if err := o.Deleted(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if indexed != 1 || unindexed != 0 {
		t.Errorf("soft delete: indexed=%d unindexed=%d, want 1/0", indexed, unindexed)
	}
	if err := o.ForceDeleted(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if unindexed != 1 {
		t.Errorf("force delete: unindexed=%d, want 1", unindexed)
	}
}
