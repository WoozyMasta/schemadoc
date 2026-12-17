// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package constraints_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/woozymasta/schemadoc/constraints"
)

// TestFieldIndex checks actual parent edges when names contain path syntax.
func TestFieldIndex(t *testing.T) {
	t.Parallel()

	v := compile(t, `{
   "$defs":{"value":{"type":"integer","minimum":-9223372036854775808}},
   "properties":{
     "a.b[]":{"items":{"additionalProperties":{"$ref":"#/$defs/value"}}},
     "other":{"maxLength":5}
   }
 }`)

	const (
		property = `$["a.b[]"]`
		items    = property + "[]"
		leaf     = items + ".*"
	)

	index := v.Index(constraints.Only(constraints.Minimum))
	paths := slices.Sorted(maps.Keys(index))

	if !slices.Equal(paths, []string{"$", property, items, leaf}) {
		t.Fatalf("unexpected paths: %v", paths)
	}

	field := index[leaf]
	if field.Parent != items ||
		index[items].Parent != property ||
		index[property].Parent != "$" ||
		index["$"].Parent != "" ||
		field.Literal(constraints.Type) != `"integer"` ||
		field.Literal(constraints.Minimum) != "-9223372036854775808" {
		t.Fatalf("unexpected index: %+v", index)
	}

	field.Rules[0].Value[0] = '0'
	all := v.Index(nil)

	if len(all) != 5 || all[leaf].Literal(constraints.Minimum) != "-9223372036854775808" {
		t.Fatal("incomplete or shared index")
	}

	if got := v.Index(constraints.Only()); len(got) != 0 {
		t.Fatal(got)
	}
}

// TestRepeatedKeyword preserves every conjunct without choosing a bound by order.
func TestRepeatedKeyword(t *testing.T) {
	t.Parallel()

	v := compile(t, `{"allOf":[{"minimum":2},{"minimum":4}]}`)
	index := v.Index(constraints.Only(constraints.Minimum))
	field := index["$"]

	if len(field.Rules) != 2 ||
		field.Literal(constraints.Minimum) != "" ||
		field.Literal(constraints.Maximum) != "" {
		t.Fatal(field)
	}
}
