// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package constraints_test

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/woozymasta/schemadoc/constraints"
)

// TestValidateDecoded compares the complete filtered output including exact numeric literals.
func TestValidateDecoded(t *testing.T) {
	t.Parallel()

	v := compile(t, `{
   "properties":{"ids":{"items":{"maximum":9223372036854775807}}},
   "additionalProperties":false
 }`)
	filter := constraints.Only(constraints.Maximum)
	want := validate(t, v, `{"ids":[0,9223372036854775808,1e20],"extra":true}`, filter)
	instance := map[string]any{
		"ids":   []any{int64(0), uint64(1) << 63, json.Number("1e20")},
		"extra": true,
	}
	got, err := v.Validate(instance, filter)

	if err != nil || len(got) != 2 || !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded = %+v, %v, JSON = %+v", got, err, want)
	}
}

// TestDecodedContainers distinguishes JSON null from typed empty containers.
func TestDecodedContainers(t *testing.T) {
	t.Parallel()

	v := compile(t, `{"type":["object","array"],"minItems":1,"minProperties":1}`)

	for _, test := range []struct {
		value   any
		keyword constraints.Keyword
	}{
		{
			value:   nil,
			keyword: constraints.Type,
		},
		{
			value:   []any(nil),
			keyword: constraints.MinItems,
		},
		{
			value:   map[string]any(nil),
			keyword: "minProperties",
		},
	} {
		got, err := v.Validate(test.value)
		if err != nil || len(got) != 1 || got[0].Keyword != test.keyword {
			t.Fatalf("%T: %+v, %v", test.value, got, err)
		}
	}
}

// TestInvalidDecoded rejects non-JSON values even under an unrestricted schema.
func TestInvalidDecoded(t *testing.T) {
	t.Parallel()

	v := compile(t, "true")
	if _, err := v.ValidateJSON([]byte("1e999999999")); err == nil {
		t.Fatal("accepted unsupported exponent")
	}

	cyclic := make([]any, 1)
	cyclic[0] = cyclic

	for _, value := range []any{
		math.NaN(),
		math.Inf(-1),
		float32(math.Inf(1)),
		json.Number(""),
		json.Number("1.2.3"),
		json.Number("1e999999999"),
		[]int{1},
		struct{}{},
		cyclic,
	} {
		got, err := v.Validate(map[string]any{"ignored": value}, constraints.Only())
		if err == nil || len(got) != 0 {
			t.Errorf("expected input error for %T", value)
		}
	}
}
