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

package metafilter

import "testing"

func TestBooleanKeysFromMapping(t *testing.T) {
	mapping := map[string]interface{}{
		"ragflow_doc_meta_tenant": map[string]interface{}{
			"mappings": map[string]interface{}{
				"properties": map[string]interface{}{
					"meta_fields": map[string]interface{}{
						"properties": map[string]interface{}{
							"_isCurrent": map[string]interface{}{"type": "boolean"},
							"title":      map[string]interface{}{"type": "text"},
						},
					},
				},
			},
		},
	}
	keys := BooleanKeysFromMapping(mapping)
	if !keys["_isCurrent"] || keys["title"] {
		t.Fatalf("boolean keys = %#v", keys)
	}
}

func TestRewriteBooleanValues(t *testing.T) {
	conditions := []map[string]interface{}{
		{"key": "_isCurrent", "op": "=", "value": "true"},
		{"key": "title", "op": "=", "value": "true"},
		{"key": "_isCurrent", "op": "in", "value": []interface{}{"false", "other"}},
	}
	got := RewriteBooleanValues(conditions, map[string]bool{"_isCurrent": true})
	if got[0]["value"] != true {
		t.Fatalf("equals value = %#v, want true", got[0]["value"])
	}
	if got[1]["value"] != "true" {
		t.Fatalf("text field was rewritten: %#v", got[1]["value"])
	}
	members, _ := got[2]["value"].([]interface{})
	if len(members) != 2 || members[0] != false || members[1] != "other" {
		t.Fatalf("in values = %#v", got[2]["value"])
	}
	if conditions[0]["value"] != "true" {
		t.Fatal("rewrite mutated the input condition")
	}
}
