package handler

import (
	"context"
	"testing"

	"ragflow/internal/common"
)

func TestMetadataFiltersFromQuery(t *testing.T) {
	filters, empty := metadataFiltersFromQuery(map[string][]string{
		"_isCurrent": {"true"},
		"tag":        {"a", "b"},
	})
	if empty {
		t.Fatal("usable values must not be an empty match")
	}
	if len(filters) != 2 {
		t.Fatalf("filters=%d, want 2", len(filters))
	}
	byKey := map[string]map[string]interface{}{}
	for _, filter := range filters {
		key, _ := filter["key"].(string)
		byKey[key] = filter
	}
	if byKey["_isCurrent"]["op"] != "=" || byKey["_isCurrent"]["value"] != "true" {
		t.Fatalf("current filter=%v", byKey["_isCurrent"])
	}
	if byKey["tag"]["op"] != "in" {
		t.Fatalf("tag filter=%v", byKey["tag"])
	}
}

func TestMetadataFiltersFromQueryEmptyValue(t *testing.T) {
	filters, empty := metadataFiltersFromQuery(map[string][]string{"author": {"  "}})
	if !empty || filters != nil {
		t.Fatalf("empty value: filters=%v empty=%v", filters, empty)
	}
}

func TestIntersectDocIDLists(t *testing.T) {
	got := intersectDocIDLists([]string{"a", "b", "a"}, []string{"b", "c"})
	if len(got) != 1 || got[0] != "b" {
		t.Fatalf("intersect=%v", got)
	}
	if len(intersectDocIDLists(nil, []string{"a"})) != 0 {
		t.Fatal("empty left must match nothing")
	}
}

func TestPushdownDocumentMetadataIDsWithoutEngine(t *testing.T) {
	ids, ok := pushdownDocumentMetadataIDs(context.Background(), "kb-1", nil, &common.MetaFilterInput{
		Logic: "and",
		Conditions: []common.MetaCondition{{
			Operator: "=",
			Key:      "_isCurrent",
			Value:    "true",
		}},
	})
	if ok || ids != nil {
		t.Fatalf("missing engine must fall back, ids=%v ok=%v", ids, ok)
	}
}
