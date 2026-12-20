//
//  Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
//
//  Licensed under the Apache License, Version 2.0 (the "License");
//  you may not use this file except in compliance with the License.
//  You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
//  Unless required by applicable law or agreed to in writing, software
//  distributed under the License is distributed on an "AS IS" BASIS,
//  WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
//  See the License for the specific language governing permissions and
//  limitations under the License.
//

package elasticsearch

import (
	"reflect"
	"testing"

	"ragflow/internal/engine/internal/esoscommon"
	"ragflow/internal/engine/types"
)

// TestParseOrderByExprSortsStoredID guards two behaviors of the same id sort:
// the logical "id" column is not emitted (it is the Elasticsearch _id shim, and
// ordering on _id needs indices.id_field_data, which is off by default), while
// an explicit stored id sorts the keyword field. A stored id mixed with another
// field keeps both.
func TestParseOrderByExprSortsStoredID(t *testing.T) {
	idAsc := map[string]interface{}{
		"id": map[string]interface{}{"order": "asc", "unmapped_type": "keyword"},
	}
	cases := []struct {
		name string
		expr *types.OrderByExpr
		want []map[string]interface{}
	}{
		{
			name: "logical asc id is not sorted",
			expr: (&types.OrderByExpr{}).Asc("id"),
			want: nil,
		},
		{
			name: "logical desc id is not sorted",
			expr: (&types.OrderByExpr{}).Desc("id"),
			want: nil,
		},
		{
			name: "stored chunk id is sortable",
			expr: (&types.OrderByExpr{}).AscStored("id"),
			want: []map[string]interface{}{idAsc},
		},
		{
			name: "logical id mixed with other fields keeps the others",
			expr: (&types.OrderByExpr{}).Asc("weight_flt").Asc("id"),
			want: []map[string]interface{}{
				{"weight_flt": map[string]interface{}{"order": "asc", "unmapped_type": "float"}},
			},
		},
		{
			name: "stored id mixed with other fields keeps both",
			expr: (&types.OrderByExpr{}).Asc("weight_flt").AscStored("id"),
			want: []map[string]interface{}{
				{"weight_flt": map[string]interface{}{"order": "asc", "unmapped_type": "float"}},
				idAsc,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := esoscommon.ParseOrderByExpr(tc.expr)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("esoscommon.ParseOrderByExpr(%v) = %#v, want %#v", tc.expr, got, tc.want)
			}
		})
	}
}

// TestParseOrderByExprIDNotDroppedToIDMetadata is the explicit regression guard:
// parseOrderByExpr must never emit a {"_id": ...} sort for the logical id column.
func TestParseOrderByExprIDNotDroppedToIDMetadata(t *testing.T) {
	got := esoscommon.ParseOrderByExpr((&types.OrderByExpr{}).Asc("id"))
	for _, sort := range got {
		if _, ok := sort["_id"]; ok {
			t.Fatalf("esoscommon.ParseOrderByExpr(id) emitted a _id sort %#v; this breaks on default ES 8.x", sort)
		}
	}
}
