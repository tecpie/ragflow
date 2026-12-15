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

import "strings"

// BooleanKeysFromMapping reads an Elasticsearch/OpenSearch _mapping response
// and returns meta_fields keys stored as boolean. A term on the .keyword
// sub-field misses those keys, so callers rewrite "true"/"false" to bool
// before building the filter.
func BooleanKeysFromMapping(mapping map[string]interface{}) map[string]bool {
	keys := map[string]bool{}
	for _, indexBody := range mapping {
		body, _ := indexBody.(map[string]interface{})
		mappings, _ := body["mappings"].(map[string]interface{})
		props, _ := mappings["properties"].(map[string]interface{})
		meta, _ := props["meta_fields"].(map[string]interface{})
		fields, _ := meta["properties"].(map[string]interface{})
		for name, raw := range fields {
			field, _ := raw.(map[string]interface{})
			if field["type"] == "boolean" {
				keys[name] = true
			}
		}
	}
	return keys
}

// RewriteBooleanValues turns "true"/"false" strings into bools for keys the
// index mapped as boolean. Other keys keep their string form so an exact
// keyword match is unchanged.
func RewriteBooleanValues(conditions []map[string]interface{}, boolKeys map[string]bool) []map[string]interface{} {
	if len(boolKeys) == 0 {
		return conditions
	}
	out := make([]map[string]interface{}, len(conditions))
	for i, cond := range conditions {
		key, _ := cond["key"].(string)
		if !boolKeys[key] {
			out[i] = cond
			continue
		}
		copied := make(map[string]interface{}, len(cond))
		for k, v := range cond {
			copied[k] = v
		}
		copied["value"] = coerceBoolWord(cond["value"])
		out[i] = copied
	}
	return out
}

func coerceBoolWord(value interface{}) interface{} {
	switch v := value.(type) {
	case string:
		if b, ok := boolWord(v); ok {
			return b
		}
	case []interface{}:
		out := make([]interface{}, len(v))
		for i, item := range v {
			out[i] = coerceBoolWord(item)
		}
		return out
	}
	return value
}

func boolWord(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}
