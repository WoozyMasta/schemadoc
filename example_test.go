// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemadoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// TestGenerateExampleJSONAllMode checks inclusion of optional properties.
func TestGenerateExampleJSONAllMode(t *testing.T) {
	t.Parallel()

	schema := buildExampleSchemaFixture(t)

	gotBytes, err := GenerateExample(schema, ExampleOptions{})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	var got map[string]any

	if err := json.Unmarshal(gotBytes, &got); err != nil {
		t.Fatalf("unmarshal generated json: %v", err)
	}

	want := map[string]any{
		"name":     "demo",
		"mode":     "safe",
		"count":    float64(0),
		"features": []any{"<string>"},
		"settings": map[string]any{
			"enabled": true,
			"note":    "<string>",
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("all mode mismatch\ngot:  %#v\nwant: %#v", got, want)
	}
}

// TestGenerateExampleJSONRequiredMode checks omission of optional properties.
func TestGenerateExampleJSONRequiredMode(t *testing.T) {
	t.Parallel()

	schema := buildExampleSchemaFixture(t)

	gotBytes, err := GenerateExample(schema, ExampleOptions{Mode: ExampleModeRequired})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	var got map[string]any

	if err := json.Unmarshal(gotBytes, &got); err != nil {
		t.Fatalf("unmarshal generated json: %v", err)
	}

	want := map[string]any{
		"name": "demo",
		"settings": map[string]any{
			"enabled": true,
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("required mode mismatch\ngot:  %#v\nwant: %#v", got, want)
	}
}

// TestGenerateExampleYAMLRequiredMode checks required properties in annotated YAML.
func TestGenerateExampleYAMLRequiredMode(t *testing.T) {
	t.Parallel()

	schema := buildExampleSchemaFixture(t)

	gotBytes, err := GenerateExample(schema, ExampleOptions{Format: ExampleFormatYAML, Mode: ExampleModeRequired})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	got := string(gotBytes)
	assertContains(t, got, "# Service Name")
	assertContains(t, got, "# Human-readable service name.")
	assertContains(t, got, "name: demo")
	assertContains(t, got, "settings:")
	assertContains(t, got, "# Enabled")
	assertContains(t, got, "# Enables processing flow.")
	assertContains(t, got, "enabled: true")
	assertNotContains(t, got, "mode:")
	assertNotContains(t, got, "count:")
}

// TestYAMLNumberSerializationPreservesJSONLexemes checks precision across JSON and YAML encoding.
func TestYAMLNumberSerializationPreservesJSONLexemes(t *testing.T) {
	t.Parallel()

	node, err := yamlNodeForValue(map[string]any{
		"large":      json.Number("9007199254740993"),
		"decimal":    json.Number("1.2300"),
		"scientific": json.Number("1e+03"),
	})
	if err != nil {
		t.Fatalf("yamlNodeForValue: %v", err)
	}

	got, err := marshalExampleYAMLNode(node, 2)
	if err != nil {
		t.Fatalf("marshalExampleYAMLNode: %v", err)
	}

	output := string(got)
	for _, value := range []string{
		"9007199254740993",
		"1.2300",
		"1e+03",
	} {
		if !strings.Contains(output, value) {
			t.Fatalf("YAML output %q does not contain %q", output, value)
		}
	}

	if strings.Contains(output, `"9007199254740993"`) {
		t.Fatalf("large integer was encoded as a YAML string: %q", output)
	}
}

// TestGenerateExampleYAMLCommentsIncludeEnumValues checks enum annotations alongside generated values.
func TestGenerateExampleYAMLCommentsIncludeEnumValues(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"mode": map[string]any{
				"type": "string",
				"enum": []any{"safe", "fast", "debug"},
			},
		},
	})

	gotBytes, err := GenerateExample(schema, ExampleOptions{Format: ExampleFormatYAML, Mode: ExampleModeAll})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	assertContains(t, string(gotBytes), "# Allowed values: safe, fast, debug")
}

// TestGenerateExampleYAMLDisableCommentsKeepsXOrder preserves key order when annotations are disabled.
func TestGenerateExampleYAMLDisableCommentsKeepsXOrder(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"first": map[string]any{
				"type":    "string",
				"x-order": 2,
			},
			"second": map[string]any{
				"type":    "string",
				"x-order": 1,
			},
		},
	})

	gotBytes, err := GenerateExample(schema, ExampleOptions{
		Format: ExampleFormatYAML,
		YAMLComments: &YAMLCommentPolicy{
			Titles:       new(false),
			Descriptions: new(false),
			Defaults:     new(false),
			Enums:        new(false),
			Examples:     YAMLCommentExamplesNone,
		},
	})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	got := strings.TrimSpace(string(gotBytes))
	want := "second: <string>\nfirst: <string>"

	if got != want {
		t.Fatalf("unexpected generated yaml:\n%s\nwant:\n%s", got, want)
	}

	assertNotContains(t, got, "#")
}

// TestGenerateExampleYAMLCommentPolicy checks independent annotation switches.
func TestGenerateExampleYAMLCommentPolicy(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"settings": map[string]any{
				"type":        "object",
				"title":       "Settings",
				"description": "Runtime settings.",
				"default": map[string]any{
					"enabled": true,
					"labels":  []any{"demo"},
				},
				"examples": []any{
					map[string]any{
						"enabled": false,
						"labels":  []any{"example"},
					},
				},
			},
			"mode": map[string]any{
				"type": "string",
				"enum": []any{"safe", "fast"},
			},
		},
	})

	gotBytes, err := GenerateExample(schema, ExampleOptions{
		Format: ExampleFormatYAML,
		YAMLComments: &YAMLCommentPolicy{
			Examples:      YAMLCommentExamplesAll,
			ExampleFormat: YAMLCommentFormatBlock,
		},
	})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	got := string(gotBytes)
	for _, marker := range []string{
		"# Settings",
		"# Runtime settings.",
		"# Default:",
		"#   enabled: true",
		"# Example:",
		"#   enabled: false",
		"# Allowed values: safe, fast",
		"settings:",
	} {
		assertContains(t, got, marker)
	}

	withoutExamples, err := GenerateExample(schema, ExampleOptions{
		Format: ExampleFormatYAML,
		YAMLComments: &YAMLCommentPolicy{
			Titles:       new(false),
			Descriptions: new(true),
			Defaults:     new(false),
			Enums:        new(true),
			Examples:     YAMLCommentExamplesNone,
		},
	})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	withoutExamplesText := string(withoutExamples)
	assertNotContains(t, withoutExamplesText, "# Settings")
	assertContains(t, withoutExamplesText, "# Runtime settings.")
	assertNotContains(t, withoutExamplesText, "# Default:")
	assertNotContains(t, withoutExamplesText, "# Example:")
	assertContains(t, withoutExamplesText, "# Allowed values: safe, fast")
	assertContains(t, withoutExamplesText, "enabled: false")
}

// TestGenerateExampleYAMLCommentPolicyExamplesAndValues checks example selection and value formatting.
func TestGenerateExampleYAMLCommentPolicyExamplesAndValues(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"value": map[string]any{
				"type":    "string",
				"example": "legacy",
				"examples": []any{
					"",
				},
				"enum": []any{"", false, 0},
			},
		},
	})

	gotBytes, err := GenerateExample(schema, ExampleOptions{
		Format: ExampleFormatYAML,
		YAMLComments: &YAMLCommentPolicy{
			Examples:      YAMLCommentExamplesAll,
			ExampleFormat: YAMLCommentFormatInline,
		},
	})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	got := string(gotBytes)
	assertContains(t, got, `# Example: ""`)
	assertContains(t, got, `# Allowed values: "", false, 0`)
	assertNotContains(t, got, "legacy")
	assertContains(t, got, "value: \"\"")
}

// TestGenerateExampleYAMLCommentsFollowOneOfBranch uses annotations from the selected branch.
func TestGenerateExampleYAMLCommentsFollowOneOfBranch(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"oneOf": []any{
			map[string]any{
				"type":     "object",
				"required": []any{"kind"},
				"properties": map[string]any{
					"kind": map[string]any{"const": "alpha"},
					"value": map[string]any{
						"type":        "string",
						"title":       "Alpha value",
						"description": "Value used by alpha.",
						"default":     "alpha-default",
						"enum":        []any{"alpha-default"},
					},
				},
			},
			map[string]any{
				"type":     "object",
				"required": []any{"kind"},
				"properties": map[string]any{
					"kind": map[string]any{"const": "beta"},
					"value": map[string]any{
						"type":        "boolean",
						"title":       "Beta value",
						"description": "Value used by beta.",
						"default":     true,
						"enum":        []any{true},
					},
				},
			},
		},
	})

	gotBytes, err := GenerateExample(schema, ExampleOptions{Format: ExampleFormatYAML, Mode: ExampleModeAll})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	got := string(gotBytes)
	for _, marker := range []string{
		"# Alpha value",
		"# Value used by alpha.",
		"# Default: alpha-default",
		"# Allowed values: alpha-default",
	} {
		assertContains(t, got, marker)
	}

	assertNotContains(t, got, "Beta value")
	assertNotContains(t, got, "Value used by beta.")
}

// TestGenerateExampleYAMLCommentsOmitAmbiguousAnyOfAnnotations avoids attributing a value to an ambiguous branch.
func TestGenerateExampleYAMLCommentsOmitAmbiguousAnyOfAnnotations(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"examples": []any{
			map[string]any{"value": "common"},
		},
		"anyOf": []any{
			map[string]any{
				"type": "object",
				"properties": map[string]any{
					"value": map[string]any{
						"type":        "string",
						"title":       "First value",
						"description": "First branch.",
						"default":     "first",
						"enum":        []any{"common", "first"},
					},
				},
			},
			map[string]any{
				"type": "object",
				"properties": map[string]any{
					"value": map[string]any{
						"type":        "string",
						"title":       "Second value",
						"description": "Second branch.",
						"default":     "second",
						"enum":        []any{"common", "second"},
					},
				},
			},
		},
	})

	gotBytes, err := GenerateExample(schema, ExampleOptions{Format: ExampleFormatYAML, Mode: ExampleModeAll})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	got := string(gotBytes)
	for _, marker := range []string{
		"First value",
		"Second value",
		"First branch.",
		"Second branch.",
		"Allowed values:",
	} {
		assertNotContains(t, got, marker)
	}
}

// TestGenerateExampleYAMLTraversesDynamicMapsAndArrayTuples checks annotations on dynamic keys and positional items.
func TestGenerateExampleYAMLTraversesDynamicMapsAndArrayTuples(t *testing.T) {
	t.Parallel()

	objectWithValueTitle := func(title string) map[string]any {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"value": map[string]any{
					"type":  "string",
					"title": title,
				},
			},
		}
	}
	objectWithNameTitle := func(title string) map[string]any {
		return map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{
					"type":  "string",
					"title": title,
				},
			},
		}
	}

	modernSchema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"dynamic": map[string]any{
				"type": "object",
				"patternProperties": map[string]any{
					"^x-": objectWithValueTitle("Pattern value"),
				},
				"additionalProperties": objectWithValueTitle("Additional value"),
				"examples": []any{
					map[string]any{
						"x-item": map[string]any{"value": "pattern"},
						"other":  map[string]any{"value": "additional"},
					},
				},
			},
			"items": map[string]any{
				"type": "array",
				"prefixItems": []any{
					objectWithNameTitle("First item name"),
					objectWithNameTitle("Second item name"),
				},
				"items": objectWithNameTitle("Trailing item name"),
				"examples": []any{
					[]any{
						map[string]any{"name": "first"},
						map[string]any{"name": "second"},
						map[string]any{"name": "trailing"},
					},
				},
			},
		},
	})

	gotBytes, err := GenerateExample(modernSchema, ExampleOptions{
		Format: ExampleFormatYAML,
		YAMLComments: &YAMLCommentPolicy{
			Examples:      YAMLCommentExamplesNone,
			ExampleFormat: YAMLCommentFormatBlock,
		},
	})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	got := string(gotBytes)
	for _, marker := range []string{
		"# Pattern value",
		"# Additional value",
		"# First item name",
		"# Second item name",
		"# Trailing item name",
	} {
		assertContains(t, got, marker)
	}

	legacySchema := minimalSchemaBytes(t, map[string]any{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type":    "object",
		"properties": map[string]any{
			"items": map[string]any{
				"type": "array",
				"items": []any{
					objectWithNameTitle("Legacy first name"),
					objectWithNameTitle("Legacy second name"),
				},
				"additionalItems": objectWithNameTitle("Legacy additional name"),
				"examples": []any{
					[]any{
						map[string]any{"name": "first"},
						map[string]any{"name": "second"},
						map[string]any{"name": "additional"},
					},
				},
			},
		},
	})

	gotBytes, err = GenerateExample(legacySchema, ExampleOptions{
		Format:       ExampleFormatYAML,
		YAMLComments: &YAMLCommentPolicy{Examples: YAMLCommentExamplesNone},
	})
	if err != nil {
		t.Fatalf("GenerateExample legacy: %v", err)
	}

	got = string(gotBytes)
	for _, marker := range []string{
		"# Legacy first name",
		"# Legacy second name",
		"# Legacy additional name",
	} {
		assertContains(t, got, marker)
	}
}

// TestGenerateExampleYAMLCommentValuesPreserveText preserves scalar text in generated annotations.
func TestGenerateExampleYAMLCommentValuesPreserveText(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"value": map[string]any{
				"type":    "string",
				"default": "# literal\nfalse: 0\n\"quoted\": yes",
			},
		},
	})

	gotBytes, err := GenerateExample(schema, ExampleOptions{Format: ExampleFormatYAML})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	got := string(gotBytes)
	assertContains(t, got, `# Default: # literal false: 0 "quoted": yes`)

	for _, marker := range []string{
		"value: |-",
		"  # literal",
		"  false: 0",
		"  \"quoted\": yes",
	} {
		assertContains(t, got, marker)
	}
}

// TestNormalizeYAMLCommentPreservesInternalBlankLines keeps paragraph boundaries during normalization.
func TestNormalizeYAMLCommentPreservesInternalBlankLines(t *testing.T) {
	t.Parallel()

	got := normalizeYAMLComment(
		"\n\nfirst paragraph\n\nsecond paragraph\n\n",
		YAMLCommentSpacingFull,
	)
	if want := "first paragraph\n#\nsecond paragraph"; got != want {
		t.Fatalf("normalizeYAMLComment = %q, want %q", got, want)
	}

	compact := normalizeYAMLComment(
		"\n\nfirst paragraph\n\nsecond paragraph\n\n",
		YAMLCommentSpacingCompact,
	)
	if want := "first paragraph\nsecond paragraph"; compact != want {
		t.Fatalf("compact normalizeYAMLComment = %q, want %q", compact, want)
	}
}

// TestGenerateExampleYAMLPreservesParagraphComments checks multiline prose in emitted comments.
func TestGenerateExampleYAMLPreservesParagraphComments(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"value": map[string]any{
				"type":        "string",
				"description": "first paragraph\n\nsecond paragraph",
			},
		},
	})

	output, err := GenerateExample(schema, ExampleOptions{
		Format:       ExampleFormatYAML,
		YAMLComments: &YAMLCommentPolicy{Spacing: YAMLCommentSpacingFull},
	})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	assertContains(t, string(output), `# first paragraph
#
# second paragraph
value: <string>`)
}

// TestGenerateExampleYAMLFullSpacingSeparatesAnnotations checks annotation boundaries in full spacing mode.
func TestGenerateExampleYAMLFullSpacingSeparatesAnnotations(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"value": map[string]any{
				"type":        "string",
				"description": "Description.",
				"default":     "default",
			},
		},
	})

	output, err := GenerateExample(schema, ExampleOptions{
		Format:       ExampleFormatYAML,
		YAMLComments: &YAMLCommentPolicy{Spacing: YAMLCommentSpacingFull},
	})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	assertContains(t, string(output), `# Description.
#
# Default: default
value: default`)
}

// TestGenerateExampleJSONModeValidation rejects unsupported property selection modes.
func TestGenerateExampleJSONModeValidation(t *testing.T) {
	t.Parallel()

	schema := buildExampleSchemaFixture(t)
	_, err := GenerateExample(schema, ExampleOptions{Mode: "broken"})

	if !errors.Is(err, ErrUnknownExampleMode) {
		t.Fatalf("expected ErrUnknownExampleMode, got: %v", err)
	}
}

// TestGenerateExampleJSONSupportsLocalDefinitionRefs checks resolution of local definitions.
func TestGenerateExampleJSONSupportsLocalDefinitionRefs(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"$ref": "#/$defs/Config",
		"$defs": map[string]any{
			"Config": map[string]any{
				"type":     "object",
				"required": []any{"name"},
				"properties": map[string]any{
					"name": map[string]any{
						"type": "string",
					},
				},
			},
		},
	})

	data, err := GenerateExample(schema, ExampleOptions{Mode: ExampleModeRequired})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	if strings.TrimSpace(string(data)) != "{\n  \"name\": \"<string>\"\n}" {
		t.Fatalf("unexpected generated json:\n%s", string(data))
	}
}

// TestGenerateExampleJSONArrayUsesItemsExamples checks item samples in generated arrays.
func TestGenerateExampleJSONArrayUsesItemsExamples(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"$ref": "#/$defs/Config",
		"$defs": map[string]any{
			"Config": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"languages": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":     "string",
							"examples": []any{"czech", "russian"},
						},
					},
				},
			},
		},
	})

	gotBytes, err := GenerateExample(schema, ExampleOptions{})
	if err != nil {
		t.Fatalf("GenerateExample: %v", err)
	}

	var got map[string]any

	if err := json.Unmarshal(gotBytes, &got); err != nil {
		t.Fatalf("unmarshal generated json: %v", err)
	}

	want := []any{"czech", "russian"}
	if !reflect.DeepEqual(got["languages"], want) {
		t.Fatalf("languages example mismatch\ngot:  %#v\nwant: %#v", got["languages"], want)
	}
}

// TestExampleOptions checks defaults and keeps caller-owned YAML settings intact.
func TestExampleOptions(t *testing.T) {
	t.Parallel()

	schema := buildExampleSchemaFixture(t)

	defaultJSON, err := GenerateExample(schema, ExampleOptions{})
	if err != nil {
		t.Fatal(err)
	}

	explicit, err := GenerateExample(schema, ExampleOptions{Mode: ExampleModeAll, Format: ExampleFormatJSON})
	if err != nil || !bytes.Equal(defaultJSON, explicit) {
		t.Fatalf("default JSON differs from explicit options: %v", err)
	}

	policy := YAMLCommentPolicy{Titles: new(false)}
	original := policy

	if _, err := GenerateExample(schema, ExampleOptions{Format: ExampleFormatYAML, YAMLComments: &policy}); err != nil {
		t.Fatal(err)
	}

	if policy != original {
		t.Fatal("generation changed the caller's comment policy")
	}

	if _, err := GenerateExample(schema, ExampleOptions{Format: "text"}); !errors.Is(err, ErrUnknownExampleFormat) {
		t.Fatalf("unexpected format error: %v", err)
	}
}

// buildExampleSchemaFixture returns schema used across example generation tests.
func buildExampleSchemaFixture(t *testing.T) []byte {
	t.Helper()

	return minimalSchemaBytes(t, map[string]any{
		"$ref": "#/$defs/Config",
		"$defs": map[string]any{
			"Config": map[string]any{
				"type":     "object",
				"required": []any{"name", "settings"},
				"properties": map[string]any{
					"name": map[string]any{
						"type":        "string",
						"default":     "demo",
						"title":       "Service Name",
						"description": "Human-readable service name.",
					},
					"mode": map[string]any{
						"type":     "string",
						"examples": []any{"safe"},
					},
					"count": map[string]any{
						"type": "integer",
					},
					"features": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "string",
						},
					},
					"settings": map[string]any{
						"type":     "object",
						"required": []any{"enabled"},
						"properties": map[string]any{
							"enabled": map[string]any{
								"type":        "boolean",
								"default":     true,
								"title":       "Enabled",
								"description": "Enables processing flow.",
							},
							"note": map[string]any{
								"type": "string",
							},
						},
					},
				},
			},
		},
	})
}
