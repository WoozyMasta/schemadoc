// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package constraints_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/woozymasta/schemadoc/constraints"
)

// ExampleValidator_ValidateJSON selects only the range checks used by a linter.
func ExampleValidator_ValidateJSON() {
	v, err := constraints.Compile([]byte(
		`{"properties":{"ids":{"items":{"minimum":0}}}}`,
	))
	if err != nil {
		panic(err)
	}

	findings, err := v.ValidateJSON(
		[]byte(`{"ids":[0,-1]}`), constraints.Only(constraints.Minimum),
	)
	if err != nil {
		panic(err)
	}

	for i := range findings {
		f := &findings[i]
		fmt.Println(f.InstancePath, f.Keyword, string(f.Expected))
	}

	// Output: $.ids[1] minimum 0
}

// TestExactBounds checks both sides of the signed integer limit without float rounding.
func TestExactBounds(t *testing.T) {
	t.Parallel()

	v := compile(t, `{
   "$defs":{"id":{"maximum":9223372036854775807}},
   "properties":{"ids":{"items":{"$ref":"#/$defs/id"}}}
 }`)

	for _, value := range []string{
		"9223372036854775807",
		"9223372036854775808",
	} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			got := validate(t, v, `{"ids":[`+value+`]}`)
			if value == "9223372036854775807" {
				if len(got) != 0 {
					t.Fatal(got)
				}

				return
			}

			if len(got) != 1 {
				t.Fatal(got)
			}

			f := &got[0]
			if f.Keyword != constraints.Maximum ||
				f.InstancePath.Pattern() != "$.ids[]" ||
				f.SchemaPath != "#/$defs/id/maximum" ||
				string(f.Expected) != "9223372036854775807" ||
				string(f.Actual) != value {
				t.Fatalf("%+v", f)
			}
		})
	}
}

// TestInstancePaths distinguishes numeric property names from indices and escapes pointers.
func TestInstancePaths(t *testing.T) {
	v := compile(t, `{"properties":{"0":{"properties":{"a/b~c":{"items":{"minimum":0}}}}}}`)
	got := validate(t, v, `{"0":{"a/b~c":[0,0,-1,0,0,0,0,0,0,0,-2]}}`)

	if len(got) != 2 ||
		got[0].InstancePath.Pointer() != "/0/a~1b~0c/2" ||
		got[1].InstancePath.String() != `$["0"]["a/b~c"][10]` ||
		got[0].SchemaPath != "#/properties/0/properties/a~1b~0c/items/minimum" {
		t.Fatal(got)
	}
}

// TestFilterBranches ensures a failed branch never leaks into independent diagnostics.
func TestFilterBranches(t *testing.T) {
	v := compile(t, `{"anyOf":[{"minimum":5},{"maximum":0}],"allOf":[{"minimum":2}]}`)
	got := validate(t, v, "1")

	if len(got) != 2 {
		t.Fatal(got)
	}

	selected := validate(t, v, "1", constraints.Only("anyOf"))
	if len(selected) != 1 || len(selected[0].Causes) != 2 {
		t.Fatal(selected)
	}

	if got := validate(t, v, "1", constraints.Only("minimum"), constraints.Only("maximum")); len(got) != 0 {
		t.Fatal(got)
	}

	if got := validate(t, v, "5"); len(got) != 0 {
		t.Fatal(got)
	}
}

// TestObjects checks stable property order and empty array counts.
func TestObjects(t *testing.T) {
	v := compile(t, `{"required":["z","a"],"additionalProperties":false,"properties":{"x":{"minItems":1}}}`)
	got := validate(t, v, `{"c":1,"b":2,"x":[]}`)

	if len(got) != 3 ||
		!slices.Equal(got[0].Names, []string{"b", "c"}) ||
		!slices.Equal(got[1].Names, []string{"a", "z"}) ||
		got[2].Keyword != constraints.MinItems ||
		got[2].Size != 0 {
		t.Fatal(got)
	}
}

// TestFields checks sibling rules and recursion through a shared local definition.
func TestFields(t *testing.T) {
	v := compile(t, `{
  "$defs":{"node":{"properties":{"next":{"$ref":"#/$defs/node"},"x":{"minimum":1}}}},
  "properties":{"a":{"$ref":"#/$defs/node","allOf":[{"required":["x"],"properties":{"x":{"maximum":9}}}]},
  "b":{"additionalProperties":{"$ref":"#/$defs/node"}}}
 }`)

	var paths []string

	for field := range v.Fields() {
		paths = append(paths, field.Path)
		if field.Path == "$.a.next" && !field.Recursive {
			t.Fatal(field)
		}
	}

	if !slices.Equal(paths, []string{
		"$",
		"$.a",
		"$.a.next",
		"$.a.x",
		"$.b",
		"$.b.*",
		"$.b.*.next",
		"$.b.*.x",
	}) {
		t.Fatal(paths)
	}

	field, ok := v.Lookup("$.a.x")
	if !ok || !field.Required || len(field.Rules) != 2 {
		t.Fatal(field)
	}

	field.Rules[0].Value[0] = '0'
	again, _ := v.Lookup("$.a.x")

	if string(again.Rules[0].Value) == "0" {
		t.Fatal("shared rule data")
	}
}

// TestInvalidInput separates schema and input errors from a rejecting schema.
func TestInvalidInput(t *testing.T) {
	for _, raw := range []string{
		`{} {}`,
		`{"minItems":-1}`,
		`{"$ref":"https://example.invalid/schema"}`,
	} {
		if _, err := constraints.Compile([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}

	v := compile(t, "false")
	if _, err := v.ValidateJSON([]byte("1 2")); err == nil {
		t.Fatal("accepted trailing value")
	}

	if got := validate(t, v, "null"); len(got) != 1 ||
		got[0].Keyword != "false" ||
		!json.Valid(got[0].Actual) {
		t.Fatal(got)
	}
}

// compile prepares a reusable test schema.
func compile(t *testing.T, raw string) *constraints.Validator {
	t.Helper()

	v, err := constraints.Compile([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}

	return v
}

// validate rejects operational failures in fixtures with valid JSON.
func validate(
	t *testing.T,
	v *constraints.Validator,
	raw string,
	filters ...constraints.Filter,
) []constraints.Violation {
	t.Helper()

	out, err := v.ValidateJSON([]byte(raw), filters...)
	if err != nil {
		t.Fatal(err)
	}

	return out
}
