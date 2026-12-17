// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemadoc

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// TestMaterializationCandidateOrderAndValidation checks candidate priority and rejection of invalid samples.
func TestMaterializationCandidateOrderAndValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		schema map[string]any
		want   string
	}{
		{
			name: "const before examples",
			schema: map[string]any{
				"type":     "integer",
				"const":    3,
				"examples": []any{4},
				"default":  5,
				"enum":     []any{3, 6},
			},
			want: "3",
		},
		{
			name: "numeric const keeps values differing above float precision distinct",
			schema: map[string]any{
				"type":  "integer",
				"const": json.Number("9007199254740993"),
				"enum": []any{
					json.Number("9007199254740992"),
					json.Number("9007199254740993"),
				},
			},
			want: "9007199254740993",
		},
		{
			name: "valid example before default",
			schema: map[string]any{
				"type":     "string",
				"examples": []any{"valid", "later"},
				"default":  "default",
			},
			want: `"valid"`,
		},
		{
			name: "invalid example falls through",
			schema: map[string]any{
				"type":      "string",
				"examples":  []any{"too long"},
				"default":   "ok",
				"maxLength": 2,
			},
			want: `"ok"`,
		},
		{
			name: "singular example is ignored",
			schema: map[string]any{
				"type":    "string",
				"example": "legacy",
			},
			want: `"<string>"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := GenerateExample(minimalSchemaBytes(t, test.schema), ExampleOptions{})
			if err != nil {
				t.Fatalf("GenerateExample: %v", err)
			}

			if strings.TrimSpace(string(got)) != test.want {
				t.Fatalf("example = %s, want %s", got, test.want)
			}
		})
	}
}

// TestEqualJSONValueUsesExactNumericEquality compares JSON numbers without rounding through float64.
func TestEqualJSONValueUsesExactNumericEquality(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		left  any
		right any
		want  bool
	}{
		{
			name:  "different lexical decimal forms",
			left:  json.Number("1"),
			right: json.Number("1.0"),
			want:  true,
		},
		{
			name:  "large adjacent integers",
			left:  json.Number("9007199254740993"),
			right: json.Number("9007199254740992"),
			want:  false,
		},
		{
			name:  "number and string",
			left:  json.Number("1"),
			right: "1",
			want:  false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := equalJSONValue(test.left, test.right); got != test.want {
				t.Fatalf("equalJSONValue(%#v, %#v) = %t, want %t", test.left, test.right, got, test.want)
			}
		})
	}
}

// TestMaterializationScalarConstraints checks synthesized values against scalar bounds.
func TestMaterializationScalarConstraints(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		schema map[string]any
		want   string
	}{
		{
			name: "bounded string",
			schema: map[string]any{
				"type":      "string",
				"minLength": 3,
				"maxLength": 3,
			},
			want: `"aaa"`,
		},
		{
			name: "unicode length",
			schema: map[string]any{
				"type":      "string",
				"examples":  []any{"é"},
				"minLength": 2,
				"maxLength": 2,
			},
			want: `"aa"`,
		},
		{
			name: "simple pattern",
			schema: map[string]any{
				"type":    "string",
				"pattern": "^[0-9]+$",
			},
			want: `"0"`,
		},
		{
			name: "format example",
			schema: map[string]any{
				"type":   "string",
				"format": "email",
			},
			want: `"user@example.com"`,
		},
		{
			name: "integer multiple",
			schema: map[string]any{
				"type":       "integer",
				"minimum":    1,
				"maximum":    5,
				"multipleOf": 2,
			},
			want: "2",
		},
		{
			name: "exclusive integer bounds",
			schema: map[string]any{
				"type":             "integer",
				"exclusiveMinimum": 1,
				"exclusiveMaximum": 3,
			},
			want: "2",
		},
		{
			name: "multipleOf decimal",
			schema: map[string]any{
				"type":       "number",
				"minimum":    json.Number("0.2"),
				"maximum":    json.Number("0.25"),
				"multipleOf": json.Number("0.1"),
			},
			want: "0.2",
		},
		{
			name: "multipleOf hundredth",
			schema: map[string]any{
				"type":       "number",
				"minimum":    json.Number("0.03"),
				"maximum":    json.Number("0.03"),
				"multipleOf": json.Number("0.01"),
			},
			want: "0.03",
		},
		{
			name: "multipleOf scientific notation",
			schema: map[string]any{
				"type":       "number",
				"minimum":    json.Number("1e-2"),
				"maximum":    json.Number("1e-2"),
				"multipleOf": json.Number("1e-2"),
			},
			want: "0.01",
		},
		{
			name: "large integer bound",
			schema: map[string]any{
				"type":    "integer",
				"minimum": json.Number("9007199254740993"),
				"maximum": json.Number("9007199254740993"),
			},
			want: "9007199254740993",
		},
		{
			name: "negative decimal bounds",
			schema: map[string]any{
				"type":    "number",
				"minimum": json.Number("-2.5"),
				"maximum": json.Number("-2.5"),
			},
			want: "-2.5",
		},
		{
			name: "exclusive decimal bounds",
			schema: map[string]any{
				"type":             "number",
				"exclusiveMinimum": json.Number("1"),
				"maximum":          json.Number("1.1"),
				"multipleOf":       json.Number("0.1"),
			},
			want: "1.1",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := GenerateExample(minimalSchemaBytes(t, test.schema), ExampleOptions{})
			if err != nil {
				t.Fatalf("GenerateExample: %v", err)
			}

			if strings.TrimSpace(string(got)) != test.want {
				t.Fatalf("example = %s, want %s", got, test.want)
			}
		})
	}
}

// TestMaterializationLargeStringConstraintDoesNotAllocate rejects excessive string lengths before allocation.
func TestMaterializationLargeStringConstraintDoesNotAllocate(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type":      "string",
		"minLength": maxGeneratedStringLength + 1,
		"maxLength": maxGeneratedStringLength + 2,
	})

	_, err := GenerateExample(schema, ExampleOptions{})
	if !errors.Is(err, ErrUnsupportedMaterialization) {
		t.Fatalf("error = %v, want ErrUnsupportedMaterialization", err)
	}
}

// TestMaterializationImpossibleMultipleOf checks incompatible numeric intervals and divisibility.
func TestMaterializationImpossibleMultipleOf(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type":       "number",
		"minimum":    0.1,
		"maximum":    0.2,
		"multipleOf": 0.3,
	})

	_, err := GenerateExample(schema, ExampleOptions{})
	if !errors.Is(err, ErrMaterializationUnsatisfiable) {
		t.Fatalf("error = %v, want ErrMaterializationUnsatisfiable", err)
	}
}

// TestMaterializationWholeValueCandidates checks complete object and array samples.
func TestMaterializationWholeValueCandidates(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"default": map[string]any{
			"name": "from default",
		},
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	})

	got, err := GenerateExample(schema, ExampleOptions{Mode: ExampleModeRequired})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	if strings.TrimSpace(string(got)) != "{\n  \"name\": \"from default\"\n}" {
		t.Fatalf("example = %s", got)
	}
}

// TestMaterializationStructuredErrors checks error codes, paths and sentinel matches.
func TestMaterializationStructuredErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		schema []byte
		code   ExampleErrorCode
		path   string
		is     error
	}{
		{
			name:   "false schema",
			schema: []byte(`false`),
			code:   ExampleUnsatisfiable,
			path:   "#",
			is:     ErrMaterializationUnsatisfiable,
		},
		{
			name:   "external reference",
			schema: minimalSchemaBytes(t, map[string]any{"$ref": "https://example.invalid/schema.json"}),
			code:   ExampleExternalRef,
			path:   "#/$ref",
			is:     ErrExternalSchemaReference,
		},
		{
			name:   "missing local reference",
			schema: minimalSchemaBytes(t, map[string]any{"$ref": "#/$defs/Missing"}),
			code:   ExampleUnresolvedRef,
			path:   "#/$ref",
			is:     ErrUnresolvedSchemaReference,
		},
		{
			name:   "invalid local reference",
			schema: minimalSchemaBytes(t, map[string]any{"$ref": "#/$defs/value~2"}),
			code:   ExampleInvalidRef,
			path:   "#/$ref",
			is:     ErrInvalidSchemaPointer,
		},
		{
			name:   "unsupported plain-name reference",
			schema: minimalSchemaBytes(t, map[string]any{"$ref": "#value"}),
			code:   ExampleUnsupportedRef,
			path:   "#/$ref",
			is:     ErrUnsupportedSchemaReference,
		},
		{
			name: "recursive reference",
			schema: minimalSchemaBytes(t, map[string]any{
				"$ref": "#/$defs/Node",
				"$defs": map[string]any{
					"Node": map[string]any{
						"type":     "object",
						"required": []any{"next"},
						"properties": map[string]any{
							"next": map[string]any{"$ref": "#/$defs/Node"},
						},
					},
				},
			}),
			code: ExampleRefCycle,
			path: "#/next/$ref",
			is:   ErrSchemaReferenceCycle,
		},
		{
			name: "contradictory allOf",
			schema: minimalSchemaBytes(t, map[string]any{
				"allOf": []any{
					map[string]any{"type": "string"},
					map[string]any{"type": "number"},
				},
			}),
			code: ExampleUnsatisfiable,
			path: "#/type",
			is:   ErrMaterializationUnsatisfiable,
		},
		{
			name: "unsupported pattern synthesis",
			schema: minimalSchemaBytes(t, map[string]any{
				"type":    "string",
				"pattern": "^(?:[A-Z]{3}-){2}[0-9]{4}$",
			}),
			code: ExampleUnsupported,
			path: "#/pattern",
			is:   ErrUnsupportedMaterialization,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := GenerateExample(test.schema, ExampleOptions{})
			if err == nil {
				t.Fatal("GenerateExample unexpectedly succeeded")
			}

			var detail *ExampleError

			if !errors.As(err, &detail) {
				t.Fatalf("error = %T %v, want ExampleError", err, err)
			}

			if detail.Code != test.code || detail.Path != test.path {
				t.Fatalf("error = %+v, want code=%q path=%q", detail, test.code, test.path)
			}

			if !errors.Is(err, test.is) {
				t.Fatalf("errors.Is(%v, %v) = false", err, test.is)
			}
		})
	}
}

// TestExampleErrorPathIsLogical maps failures to instance paths instead of schema internals.
func TestExampleErrorPathIsLogical(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		schema map[string]any
		want   string
	}{
		{
			name: "nested property",
			schema: map[string]any{
				"type":     "object",
				"required": []any{"child"},
				"properties": map[string]any{
					"child": map[string]any{
						"type":     "object",
						"required": []any{"value"},
						"properties": map[string]any{
							"value": map[string]any{
								"type":    "string",
								"pattern": "^(?:[A-Z]{3}-){2}[0-9]{4}$",
							},
						},
					},
				},
			},
			want: "#/child/value/pattern",
		},
		{
			name: "tuple item",
			schema: map[string]any{
				"type":     "array",
				"minItems": 1,
				"prefixItems": []any{
					map[string]any{
						"type":    "string",
						"pattern": "^(?:[A-Z]{3}-){2}[0-9]{4}$",
					},
				},
			},
			want: "#/items/pattern",
		},
		{
			name: "required array item with optional siblings",
			schema: map[string]any{
				"type":     "object",
				"required": []any{"entries"},
				"properties": map[string]any{
					"optional": map[string]any{"type": "boolean"},
					"entries": map[string]any{
						"type":     "array",
						"minItems": 1,
						"items": map[string]any{
							"type":     "object",
							"required": []any{"value"},
							"properties": map[string]any{
								"extra": map[string]any{"type": "boolean"},
								"value": map[string]any{
									"type":    "string",
									"pattern": "^(?:[A-Z]{3}-){2}[0-9]{4}$",
								},
							},
						},
					},
				},
			},
			want: "#/entries/items/value/pattern",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := GenerateExample(minimalSchemaBytes(t, test.schema), ExampleOptions{})
			if err == nil {
				t.Fatal("GenerateExample unexpectedly succeeded")
			}

			var detail *ExampleError

			if !errors.As(err, &detail) {
				t.Fatalf("error = %T %v, want ExampleError", err, err)
			}

			if detail.Path != test.want {
				t.Fatalf("path = %q, want logical path %q", detail.Path, test.want)
			}

			if detail.Code != ExampleUnsupported ||
				!errors.Is(err, ErrUnsupportedMaterialization) {
				t.Fatalf("error = %v, want unsupported materialization", err)
			}
		})
	}
}

// TestExampleErrorDoesNotBlameOptionalProperty keeps root failures independent of optional keys.
func TestExampleErrorDoesNotBlameOptionalProperty(t *testing.T) {
	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"not":  map[string]any{},
		"properties": map[string]any{
			"optional": map[string]any{
				"type":    "string",
				"pattern": "^(?:[A-Z]{3}-){2}[0-9]{4}$",
			},
		},
	})
	_, err := GenerateExample(schema, ExampleOptions{})

	var detail *ExampleError

	if !errors.As(err, &detail) || detail.Path != "#" {
		t.Fatalf("error = %v, want failure at root", err)
	}
}

// TestNestedContradictionKeepsParentErrorClassification separates child contradictions from parent error identity.
func TestNestedContradictionKeepsParentErrorClassification(t *testing.T) {
	schema := minimalSchemaBytes(t, map[string]any{
		"type":     "object",
		"required": []any{"child"},
		"properties": map[string]any{
			"child":    false,
			"optional": map[string]any{"type": "boolean"},
		},
	})
	_, err := GenerateExample(schema, ExampleOptions{})

	var detail *ExampleError

	if !errors.As(err, &detail) ||
		detail.Code != ExampleUnsupported ||
		detail.Path != "#/child" ||
		!errors.Is(err, ErrUnsupportedMaterialization) {
		t.Fatalf("error = %v, want unsupported materialization at #/child", err)
	}

	if errors.Is(err, ErrMaterializationUnsatisfiable) {
		t.Fatalf("error = %v, nested contradiction must not change parent classification", err)
	}
}

// TestMaterializationEvaluatesCompositionBranches checks selection among composed schemas.
func TestMaterializationEvaluatesCompositionBranches(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"anyOf": []any{
			map[string]any{
				"type":  "number",
				"const": "invalid",
			},
			map[string]any{
				"type":    "string",
				"default": "selected",
			},
		},
	})

	got, err := GenerateExample(schema, ExampleOptions{})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	if strings.TrimSpace(string(got)) != `"selected"` {
		t.Fatalf("example = %s, want selected branch", got)
	}
}

// TestMaterializationCompositionSearch checks retries when local choices fail global validation.
func TestMaterializationCompositionSearch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		schema map[string]any
		want   string
	}{
		{
			name: "oneOf boundary overlap finds exclusive value",
			schema: map[string]any{
				"oneOf": []any{
					map[string]any{
						"type":    "integer",
						"minimum": 5,
						"maximum": 10,
					},
					map[string]any{
						"type":    "integer",
						"minimum": 5,
						"maximum": 15,
					},
				},
			},
			want: "15",
		},
		{
			name: "mutually exclusive object branches",
			schema: map[string]any{
				"oneOf": []any{
					map[string]any{
						"type":     "object",
						"required": []any{"kind"},
						"properties": map[string]any{
							"kind": map[string]any{"const": "alpha"},
						},
					},
					map[string]any{
						"type":     "object",
						"required": []any{"kind"},
						"properties": map[string]any{
							"kind": map[string]any{"const": "beta"},
						},
					},
				},
			},
			want: "{\n  \"kind\": \"alpha\"\n}",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := GenerateExample(minimalSchemaBytes(t, test.schema), ExampleOptions{})
			if err != nil {
				t.Fatalf("GenerateExample: %v", err)
			}

			if strings.TrimSpace(string(got)) != test.want {
				t.Fatalf("example = %s, want %s", got, test.want)
			}
		})
	}
}

// TestMaterializationRecursiveTerminalBranch checks termination through a nonrecursive alternative.
func TestMaterializationRecursiveTerminalBranch(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"$ref": "#/$defs/Node",
		"$defs": map[string]any{
			"Node": map[string]any{
				"anyOf": []any{
					map[string]any{"$ref": "#/$defs/Node"},
					map[string]any{"type": "null"},
				},
			},
		},
	})

	got, err := GenerateExample(schema, ExampleOptions{})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	if strings.TrimSpace(string(got)) != "null" {
		t.Fatalf("example = %s, want null terminal branch", got)
	}
}

// TestMaterializationObjectsAndDynamicMaps checks declared and dynamically named properties.
func TestMaterializationObjectsAndDynamicMaps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		schema map[string]any
		want   string
	}{
		{
			name: "nested map",
			schema: map[string]any{
				"type": "object",
				"additionalProperties": map[string]any{
					"type":     "object",
					"required": []any{"enabled"},
					"properties": map[string]any{
						"enabled": map[string]any{"type": "boolean"},
					},
				},
			},
			want: `{
  "example": {
    "enabled": false
  }
}`,
		},
		{
			name: "property name example",
			schema: map[string]any{
				"type": "object",
				"propertyNames": map[string]any{
					"type":     "string",
					"examples": []any{"tenant"},
				},
				"additionalProperties": map[string]any{"type": "string"},
			},
			want: "{\n  \"tenant\": \"<string>\"\n}",
		},
		{
			name: "forbidden pattern key is not invented",
			schema: map[string]any{
				"type": "object",
				"propertyNames": map[string]any{
					"type":    "string",
					"pattern": "^x-",
				},
				"patternProperties": map[string]any{
					"^x-": map[string]any{"type": "string"},
				},
				"additionalProperties": map[string]any{"type": "string"},
			},
			want: "{}",
		},
		{
			name: "additional properties false",
			schema: map[string]any{
				"type":                 "object",
				"additionalProperties": false,
			},
			want: "{}",
		},
		{
			name: "overlapping object terms",
			schema: map[string]any{
				"allOf": []any{
					map[string]any{
						"type": "object",
						"properties": map[string]any{
							"declared": map[string]any{"type": "string"},
						},
					},
					map[string]any{
						"type":                 "object",
						"additionalProperties": false,
					},
				},
			},
			want: "{}",
		},
		{
			name: "optional false property is omitted",
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"forbidden": false,
					"visible":   map[string]any{"type": "string"},
				},
			},
			want: "{\n  \"visible\": \"<string>\"\n}",
		},
		{
			name: "dynamic entry respects bounds",
			schema: map[string]any{
				"type":          "object",
				"minProperties": 1,
				"maxProperties": 1,
				"propertyNames": map[string]any{
					"type":     "string",
					"examples": []any{"tenant"},
				},
				"additionalProperties": map[string]any{"type": "integer"},
			},
			want: "{\n  \"tenant\": 0\n}",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := GenerateExample(minimalSchemaBytes(t, test.schema), ExampleOptions{})
			if err != nil {
				t.Fatalf("GenerateExample: %v", err)
			}

			if strings.TrimSpace(string(got)) != test.want {
				t.Fatalf("example = %s, want %s", got, test.want)
			}
		})
	}
}

// TestMaterializationRejectsForbiddenRequiredProperty rejects required keys excluded by object constraints.
func TestMaterializationRejectsForbiddenRequiredProperty(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type":     "object",
		"required": []any{"forbidden"},
		"properties": map[string]any{
			"forbidden": false,
		},
	})

	_, err := GenerateExample(schema, ExampleOptions{})
	if !errors.Is(err, ErrMaterializationUnsatisfiable) {
		t.Fatalf("GenerateExample error = %v, want unsatisfiable", err)
	}
}

// TestMaterializationRejectsUnmaterializableNestedMap checks error propagation from nested map values.
func TestMaterializationRejectsUnmaterializableNestedMap(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type":          "object",
		"minProperties": 1,
		"additionalProperties": map[string]any{
			"type":     "object",
			"required": []any{"forbidden"},
			"properties": map[string]any{
				"forbidden": false,
			},
		},
	})

	_, err := GenerateExample(schema, ExampleOptions{})
	if !errors.Is(err, ErrUnsupportedMaterialization) {
		t.Fatalf("GenerateExample error = %v, want unsupported materialization", err)
	}
}

// TestMaterializationRejectsContradictoryObjectBounds checks incompatible property counts.
func TestMaterializationRejectsContradictoryObjectBounds(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type":          "object",
		"minProperties": 2,
		"maxProperties": 1,
	})

	_, err := GenerateExample(schema, ExampleOptions{})
	if !errors.Is(err, ErrMaterializationUnsatisfiable) {
		t.Fatalf("GenerateExample error = %v, want unsatisfiable", err)
	}
}

// TestMaterializationArraysAndTupleSemantics checks homogeneous and positional item constraints.
func TestMaterializationArraysAndTupleSemantics(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		schema map[string]any
		want   string
	}{
		{
			name: "modern heterogeneous tuple",
			schema: map[string]any{
				"type": "array",
				"prefixItems": []any{
					map[string]any{"type": "string"},
					map[string]any{"type": "integer"},
				},
				"items":    map[string]any{"type": "boolean"},
				"minItems": 2,
			},
			want: `[
  "<string>",
  0
]`,
		},
		{
			name: "legacy heterogeneous tuple",
			schema: map[string]any{
				"$schema": "http://json-schema.org/draft-04/schema#",
				"type":    "array",
				"items": []any{
					map[string]any{"type": "string"},
					map[string]any{"type": "integer"},
				},
				"additionalItems": false,
				"minItems":        2,
				"maxItems":        2,
			},
			want: `[
  "<string>",
  0
]`,
		},
		{
			name: "modern tuple may be shorter than prefix",
			schema: map[string]any{
				"type": "array",
				"prefixItems": []any{
					map[string]any{"type": "string"},
					map[string]any{"type": "integer"},
				},
				"maxItems": 1,
			},
			want: "[\n  \"<string>\"\n]",
		},
		{
			name: "legacy tuple may be shorter than tuple",
			schema: map[string]any{
				"$schema": "http://json-schema.org/draft-07/schema#",
				"type":    "array",
				"items": []any{
					map[string]any{"type": "string"},
					map[string]any{"type": "integer"},
				},
				"maxItems": 1,
			},
			want: "[\n  \"<string>\"\n]",
		},
		{
			name: "tuple minimum does not require unmaterializable positions",
			schema: map[string]any{
				"type": "array",
				"prefixItems": []any{
					map[string]any{"type": "string"},
					false,
				},
				"items":    false,
				"minItems": 1,
			},
			want: "[\n  \"<string>\"\n]",
		},
		{
			name: "tuple minimum uses valid trailing schema",
			schema: map[string]any{
				"type": "array",
				"prefixItems": []any{
					map[string]any{"type": "string"},
					map[string]any{"type": "integer"},
				},
				"items":    map[string]any{"type": "boolean"},
				"minItems": 3,
				"maxItems": 3,
			},
			want: `[
  "<string>",
  0,
  false
]`,
		},
		{
			name: "contains replaces compatible tuple position",
			schema: map[string]any{
				"type": "array",
				"prefixItems": []any{
					map[string]any{"type": "string"},
					map[string]any{"type": "integer"},
				},
				"contains": map[string]any{"const": "match"},
				"maxItems": 2,
			},
			want: `[
  "match",
  0
]`,
		},
		{
			name: "unique items meet minimum",
			schema: map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "integer"},
				"minItems":    3,
				"uniqueItems": true,
			},
			want: `[
  0,
  1,
  2
]`,
		},
		{
			name: "contains is satisfied",
			schema: map[string]any{
				"type":     "array",
				"contains": map[string]any{"const": "match"},
				"items":    map[string]any{"type": "string"},
				"maxItems": 1,
			},
			want: "[\n  \"match\"\n]",
		},
		{
			name: "zero contains maximum permits empty array",
			schema: map[string]any{
				"type":        "array",
				"contains":    map[string]any{},
				"items":       map[string]any{"type": "string"},
				"minContains": 0,
				"maxContains": 0,
			},
			want: "[]",
		},
		{
			name: "zero maximum does not materialize trailing items",
			schema: map[string]any{
				"type":     "array",
				"items":    false,
				"maxItems": 0,
			},
			want: "[]",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := GenerateExample(minimalSchemaBytes(t, test.schema), ExampleOptions{})
			if err != nil {
				t.Fatalf("GenerateExample: %v", err)
			}

			if strings.TrimSpace(string(got)) != test.want {
				t.Fatalf("example = %s, want %s", got, test.want)
			}
		})
	}
}

// TestMaterializationRejectsTupleMinimumWithoutTrailingItems rejects minimum lengths beyond the allowed tuple.
func TestMaterializationRejectsTupleMinimumWithoutTrailingItems(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		schema map[string]any
	}{
		{
			name: "modern items false",
			schema: map[string]any{
				"type": "array",
				"prefixItems": []any{
					map[string]any{"type": "string"},
				},
				"items":    false,
				"minItems": 2,
			},
		},
		{
			name: "draft 7 additional items false",
			schema: map[string]any{
				"$schema": "http://json-schema.org/draft-07/schema#",
				"type":    "array",
				"items": []any{
					map[string]any{"type": "string"},
				},
				"additionalItems": false,
				"minItems":        2,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := GenerateExample(minimalSchemaBytes(t, test.schema), ExampleOptions{})
			if !errors.Is(err, ErrMaterializationUnsatisfiable) {
				t.Fatalf("GenerateExample error = %v, want unsatisfiable", err)
			}
		})
	}
}

// TestMaterializationAdditionalObjectAssertions checks object constraints beyond declared properties.
func TestMaterializationAdditionalObjectAssertions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		schema map[string]any
		want   string
	}{
		{
			name: "not allows value outside nested schema",
			schema: map[string]any{
				"type": "string",
				"not":  map[string]any{"const": "forbidden"},
			},
			want: `"<string>"`,
		},
		{
			name: "if selects false condition branch",
			schema: map[string]any{
				"type": "string",
				"if":   map[string]any{"const": "trigger"},
				"then": false,
			},
			want: `"<string>"`,
		},
		{
			name: "dependent required adds declared property",
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"a": map[string]any{"const": "trigger"},
					"b": map[string]any{"type": "string"},
				},
				"required":          []any{"a"},
				"dependentRequired": map[string]any{"a": []any{"b"}},
			},
			want: `{
  "a": "trigger",
  "b": "<string>"
}`,
		},
		{
			name: "dependent schema adds direct requirement",
			schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"a": map[string]any{"const": "trigger"},
					"b": map[string]any{"type": "string"},
				},
				"required": []any{"a"},
				"dependentSchemas": map[string]any{
					"a": map[string]any{"required": []any{"b"}},
				},
			},
			want: `{
  "a": "trigger",
  "b": "<string>"
}`,
		},
		{
			name: "unevaluated properties provide dynamic value",
			schema: map[string]any{
				"$schema":               "https://json-schema.org/draft/2020-12/schema",
				"type":                  "object",
				"minProperties":         1,
				"unevaluatedProperties": map[string]any{"type": "string"},
			},
			want: "{\n  \"example\": \"<string>\"\n}",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := GenerateExample(minimalSchemaBytes(t, test.schema), ExampleOptions{})
			if err != nil {
				t.Fatalf("GenerateExample: %v", err)
			}

			if strings.TrimSpace(string(got)) != test.want {
				t.Fatalf("example = %s, want %s", got, test.want)
			}
		})
	}
}

// TestMaterializationRejectsImpossibleNotSchema checks exclusion of every possible candidate.
func TestMaterializationRejectsImpossibleNotSchema(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "string",
		"not":  map[string]any{},
	})

	_, err := GenerateExample(schema, ExampleOptions{})
	if !errors.Is(err, ErrUnsupportedMaterialization) {
		t.Fatalf("GenerateExample error = %v, want unsupported materialization", err)
	}
}

// TestMaterializationRejectsUnevaluatedItemsViolation checks restrictions on unconsumed array positions.
func TestMaterializationRejectsUnevaluatedItemsViolation(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "array",
		"prefixItems": []any{
			map[string]any{"type": "string"},
		},
		"unevaluatedItems": false,
		"minItems":         2,
	})

	_, err := GenerateExample(schema, ExampleOptions{})
	if !errors.Is(err, ErrMaterializationUnsatisfiable) {
		t.Fatalf("GenerateExample error = %v, want unsatisfiable", err)
	}
}
