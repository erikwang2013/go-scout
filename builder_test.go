package scout

import (
	"context"
	"errors"
	"testing"
)

type testModel struct {
	ID    int
	Title string
}

func (m testModel) ScoutKey() any     { return m.ID }
func (m testModel) TableName() string { return "items" }
func (m testModel) ToSearchableArray() map[string]any {
	return map[string]any{"title": m.Title}
}
func (m testModel) ShouldBeSearchable() bool { return true }

// stubEngine records the builder state each call receives.
type stubEngine struct {
	result       *Result
	err          error
	lastPage     int
	lastPerPage  int
	lastOffset   int
	mappedResult *Result
	updates      [][]ScoutModel
}

func (e *stubEngine) Name() string                               { return "stub" }
func (e *stubEngine) Delete(context.Context, []ScoutModel) error { return nil }
func (e *stubEngine) Update(_ context.Context, models []ScoutModel) error {
	e.updates = append(e.updates, append([]ScoutModel(nil), models...))
	return nil
}
func (e *stubEngine) Search(context.Context, *Builder) (*Result, error) {
	return e.result, e.err
}
func (e *stubEngine) Paginate(_ context.Context, b *Builder, perPage, page int) (*Result, error) {
	e.lastPage, e.lastPerPage, e.lastOffset = page, perPage, b.GetOffset()
	return e.result, e.err
}
func (e *stubEngine) MapIDs(r *Result) []any {
	if r == nil {
		return nil
	}
	out := make([]any, 0, len(r.Hits))
	for _, h := range r.Hits {
		out = append(out, h.ID)
	}
	return out
}
func (e *stubEngine) Map(_ context.Context, _ *Builder, r *Result) ([]ScoutModel, error) {
	e.mappedResult = r
	return nil, nil
}
func (e *stubEngine) GetTotalCount(r *Result) int {
	if r == nil {
		return 0
	}
	return r.Total
}
func (e *stubEngine) Flush(context.Context, ScoutModel) error { return nil }
func (e *stubEngine) CreateIndex(context.Context, string, map[string]any) (any, error) {
	return nil, nil
}
func (e *stubEngine) DeleteIndex(context.Context, string) (any, error) { return nil, nil }

// Paginating a reused builder must recompute the offset from the requested
// page instead of keeping the previous page's offset.
func TestPaginateResetsOffsetPerCall(t *testing.T) {
	e := &stubEngine{result: &Result{Hits: []Hit{{ID: 1}}, Total: 5}}
	b := NewBuilder(testModel{}, nil, e, nil, "", nil, false)
	ctx := context.Background()

	if _, err := b.Paginate(ctx, 10, 2, ""); err != nil {
		t.Fatal(err)
	}
	if e.lastPage != 2 || e.lastOffset != 10 {
		t.Errorf("page 2: page=%d offset=%d, want 2/10", e.lastPage, e.lastOffset)
	}
	if _, err := b.Paginate(ctx, 10, 1, ""); err != nil {
		t.Fatal(err)
	}
	if e.lastPage != 1 || e.lastOffset != 0 {
		t.Errorf("page 1 after page 2: page=%d offset=%d, want 1/0", e.lastPage, e.lastOffset)
	}
}

func TestCursorReturnsSearchError(t *testing.T) {
	errBoom := errors.New("boom")
	e := &stubEngine{err: errBoom}
	b := NewBuilder(testModel{}, nil, e, nil, "", nil, false)
	ch, err := b.Cursor(context.Background())
	if !errors.Is(err, errBoom) {
		t.Fatalf("Cursor error = %v, want %v", err, errBoom)
	}
	if ch != nil {
		t.Fatal("Cursor returned a channel alongside an error")
	}
}

// Result processors belong to the builder: each search/paginate applies them
// exactly once, and a nil-returning processor does not discard the result.
func TestResultProcessorsRunOncePerQuery(t *testing.T) {
	e := &stubEngine{result: &Result{Hits: []Hit{{ID: 1}}, Total: 1}}
	b := NewBuilder(testModel{}, nil, e, nil, "", nil, false)
	ctx := context.Background()
	calls := 0
	b.AddResultProcessor(func(r *Result) *Result { calls++; return r })
	b.AddResultProcessor(func(*Result) *Result { return nil })

	if _, err := b.Get(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("Get applied processors %d times, want 1", calls)
	}
	if e.mappedResult == nil || len(e.mappedResult.Hits) != 1 {
		t.Errorf("nil processor wiped the result: %+v", e.mappedResult)
	}
	calls = 0
	if _, err := b.Paginate(ctx, 10, 1, ""); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("Paginate applied processors %d times, want 1", calls)
	}
}

func TestPaginateRawDoesNotMutateHitSource(t *testing.T) {
	src := map[string]any{"title": "x"}
	e := &stubEngine{result: &Result{Hits: []Hit{{ID: 7, Source: src, Score: 1.5}}, Total: 1}}
	b := NewBuilder(testModel{}, nil, e, nil, "", nil, false)

	p, err := b.PaginateRaw(context.Background(), 10, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := src["_score"]; ok {
		t.Fatal("hitItems mutated the engine's hit.Source map")
	}
	if len(p.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(p.Items))
	}
	doc := p.Items[0].Model.ToSearchableArray()
	if doc["_score"] != 1.5 || doc["_id"] != 7 {
		t.Errorf("raw document metadata = %v", doc)
	}
}

func TestBuilderNilModelDoesNotPanic(t *testing.T) {
	b := NewBuilder(nil, nil, &stubEngine{}, nil, "", nil, false)
	if got := b.GetIndex(); got != "" {
		t.Errorf("GetIndex with nil model = %q, want empty", got)
	}
	d := b.Debug()
	if d["model"] != "" {
		t.Errorf("Debug model = %v, want empty", d["model"])
	}
	if fields := b.SearchFields(); len(fields) != 0 {
		t.Errorf("SearchFields with nil model = %v", fields)
	}
}

func TestClearAdvancedConditionsClearsOrders(t *testing.T) {
	b := NewBuilder(testModel{}, nil, &stubEngine{}, nil, "", nil, false)
	b.OrderBy("title", "asc").WhereIn("id", []any{1, 2})
	b.ClearAdvancedConditions()
	if len(b.GetOrders()) != 0 || len(b.GetSorts()) != 0 {
		t.Errorf("ClearAdvancedConditions left Orders=%v Sorts=%v", b.GetOrders(), b.GetSorts())
	}
	if len(b.advancedWheres) != 0 {
		t.Errorf("ClearAdvancedConditions left advancedWheres=%v", b.advancedWheres)
	}
}
