package engines

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/erikwang2013/go-scout"
)

func TestReadLimited(t *testing.T) {
	raw, err := readLimited(strings.NewReader("hello"), 5)
	if err != nil || string(raw) != "hello" {
		t.Fatalf("exact-limit body: %q, %v", raw, err)
	}
	if _, err := readLimited(strings.NewReader("hello!"), 5); err == nil {
		t.Fatal("oversized body must be rejected")
	}
}

func TestResultSkipsMistypedExtras(t *testing.T) {
	res := Result(nil, 1, map[string]any{
		"aggregations": "not-a-map",
		"suggestions":  42,
		"max_score":    1.5,
	})
	if res.Aggregations != nil || res.Suggestions != nil {
		t.Errorf("mistyped extras kept: %+v", res)
	}
	if res.MaxScore == nil || *res.MaxScore != 1.5 {
		t.Errorf("max_score = %v, want 1.5", res.MaxScore)
	}
	res = Result(nil, 0, map[string]any{"aggregations": map[string]any{"a": 1.0}})
	if res.Aggregations["a"] != 1.0 {
		t.Errorf("valid aggregations dropped: %v", res.Aggregations)
	}
}

type baseModel struct{}

func (baseModel) ScoutKey() any                     { return 1 }
func (baseModel) TableName() string                 { return "products" }
func (baseModel) ToSearchableArray() map[string]any { return map[string]any{} }
func (baseModel) ShouldBeSearchable() bool          { return true }

type searchNamedModel struct{ baseModel }

func (searchNamedModel) SearchableAs() string { return "products_search" }

type indexNamedModel struct{ baseModel }

func (indexNamedModel) IndexableAs() string { return "products_index" }

func TestIndexNameHonorsIndexableAs(t *testing.T) {
	cfg := scout.DefaultConfig()
	if got := IndexName(indexNamedModel{}, cfg); got != "products_index" {
		t.Errorf("IndexName(IndexableAser) = %q, want products_index", got)
	}
	if got := IndexName(searchNamedModel{}, cfg); got != "products_search" {
		t.Errorf("IndexName(SearchableAser only) = %q, want products_search", got)
	}
	if got := IndexName(baseModel{}, cfg); got != "products" {
		t.Errorf("IndexName(default) = %q, want products", got)
	}
}

type softStubModel struct {
	baseModel
	trashed bool
}

func (m softStubModel) Trashed() bool         { return m.trashed }
func (m softStubModel) DeletedAt() *time.Time { return nil }
func (m softStubModel) ToSearchableArray() map[string]any {
	return map[string]any{"title": "t"}
}

func TestWithSoftDeleteMetadata(t *testing.T) {
	t.Setenv("SCOUT_SOFT_DELETE", "")
	off := scout.DefaultConfig()
	doc := map[string]any{}
	withSoftDeleteMetadata(off, softStubModel{trashed: true}, doc)
	if _, ok := doc["__soft_deleted"]; ok {
		t.Error("metadata written while soft_delete is disabled")
	}

	t.Setenv("SCOUT_SOFT_DELETE", "1")
	on := scout.DefaultConfig()
	withSoftDeleteMetadata(on, softStubModel{trashed: true}, doc)
	if doc["__soft_deleted"] != 1 {
		t.Errorf("trashed model = %v, want __soft_deleted=1", doc)
	}
	doc = map[string]any{}
	withSoftDeleteMetadata(on, softStubModel{}, doc)
	if doc["__soft_deleted"] != 0 {
		t.Errorf("live model = %v, want __soft_deleted=0", doc)
	}
	doc = map[string]any{}
	withSoftDeleteMetadata(on, baseModel{}, doc)
	if _, ok := doc["__soft_deleted"]; ok {
		t.Error("non-soft-deletable model got metadata")
	}
}

func TestMeiliUpdateWritesSoftDeleteMetadata(t *testing.T) {
	t.Setenv("SCOUT_SOFT_DELETE", "1")
	srv, rec := mtsCapture(t, `{"taskUid":1}`)
	e := NewMeilisearch(scout.DefaultConfig())
	e.base, e.client = srv.URL, srv.Client()
	models := []scout.ScoutModel{softStubModel{trashed: true}, softStubModel{}}
	if err := e.Update(context.Background(), models); err != nil {
		t.Fatal(err)
	}
	docs := rec.List(t)
	if len(docs) != 2 {
		t.Fatalf("docs = %v", docs)
	}
	if d := docs[0].(map[string]any); d["__soft_deleted"] != 1.0 {
		t.Errorf("trashed doc = %v", d)
	}
	if d := docs[1].(map[string]any); d["__soft_deleted"] != 0.0 {
		t.Errorf("live doc = %v", d)
	}
}
