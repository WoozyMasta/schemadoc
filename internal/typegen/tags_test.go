// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"reflect"
	"testing"

	"github.com/woozymasta/schemadoc/goschema"
)

// TestInvalidConstraints rejects invalid literals and contradictory ranges.
func TestInvalidConstraints(t *testing.T) {
	t.Parallel()

	for _, tag := range []string{
		"type=invalid", "default=yes", "minimum=1,exclusiveMaximum=1",
		"multipleOf=0", "uniqueItems", "example", "maximum=1,maximum=2",
		"minItems=2", "items.minimum=2", "unknown=2",
	} {
		p := property{tag: reflect.StructTag(`jsonschema:"` + tag + `"`)}
		if err := applyTags(schema{"type": "integer"}, &p, goschema.TagsCompact); err == nil {
			t.Errorf("accepted %q", tag)
		}
	}
}
