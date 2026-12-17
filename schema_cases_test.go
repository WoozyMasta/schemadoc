// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemadoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestSchemaCorpusManifest checks the fixture catalog and its entries.
func TestSchemaCorpusManifest(t *testing.T) {
	t.Parallel()

	cases := loadSchemaCorpus(t)
	if len(cases) < 20 {
		t.Fatalf("schema corpus has %d cases, want at least 20", len(cases))
	}

	groups := make(map[string]int, len(cases))
	for _, fixture := range cases {
		if fixture.Status != "characterization" {
			t.Fatalf("case %q has unexpected status %q", fixture.Name, fixture.Status)
		}

		groups[fixture.Group]++
	}

	for _, group := range []string{"positive", "negative", "integration"} {
		if groups[group] == 0 {
			t.Fatalf("schema corpus has no %s cases", group)
		}
	}
}

// TestSchemaCorpusDocumentsAreJSON checks JSON syntax for every schema fixture.
func TestSchemaCorpusDocumentsAreJSON(t *testing.T) {
	t.Parallel()

	for _, fixture := range loadSchemaCorpus(t) {
		t.Run(fixture.Name, func(t *testing.T) {
			t.Parallel()

			var document any

			if err := json.Unmarshal(fixture.readSchemaCorpusSchema(t), &document); err != nil {
				t.Fatalf("decode schema: %v", err)
			}

			switch document.(type) {
			case bool, map[string]any:

			default:
				t.Fatalf("schema root has unsupported type %T", document)
			}
		})
	}
}

// TestValidateDecodedInstance checks instance validation after decoding.
func TestValidateDecodedInstance(t *testing.T) {
	t.Parallel()

	schema := minimalSchemaBytes(t, map[string]any{
		"type": "object",
		"required": []any{
			"name",
		},
		"properties": map[string]any{
			"name": map[string]any{
				"type": "string",
			},
		},
	})

	if err := validateDecodedInstance(schema, map[string]any{"name": "demo"}); err != nil {
		t.Fatalf("validate decoded instance: %v", err)
	}

	if err := validateDecodedInstance(schema, map[string]any{"name": 42}); err == nil {
		t.Fatal("validate decoded instance accepted an invalid value")
	}
}

// TestSchemaCorpusGeneratedExamplesValidate validates generated payloads against their source schemas.
func TestSchemaCorpusGeneratedExamplesValidate(t *testing.T) {
	t.Parallel()

	for _, fixture := range loadSchemaCorpus(t) {
		if fixture.Group != "positive" && fixture.Group != "integration" {
			continue
		}

		fixture := fixture
		t.Run(fixture.Name, func(t *testing.T) {
			t.Parallel()

			schema := fixture.readSchemaCorpusSchema(t)

			jsonExample, err := GenerateExample(schema, ExampleOptions{})
			if err != nil {
				t.Fatalf("generate json example: %v", err)
			}

			if err := validateGeneratedJSON(schema, jsonExample); err != nil {
				t.Fatalf("validate generated json example: %v", err)
			}

			yamlExample, err := GenerateExample(schema, ExampleOptions{Format: ExampleFormatYAML, Mode: ExampleModeAll})
			if err != nil {
				t.Fatalf("generate yaml example: %v", err)
			}

			if err := validateGeneratedYAML(schema, yamlExample); err != nil {
				t.Fatalf("validate generated yaml example: %v", err)
			}
		})
	}
}

// TestIntegrationCorpusOutputsAreDeterministic checks repeatability across the integration corpus.
func TestIntegrationCorpusOutputsAreDeterministic(t *testing.T) {
	t.Parallel()

	for _, fixture := range loadSchemaCorpus(t) {
		if fixture.Group != "integration" {
			continue
		}

		fixture := fixture
		t.Run(fixture.Name, func(t *testing.T) {
			t.Parallel()

			schema := fixture.readSchemaCorpusSchema(t)
			jsonFirst := generateCorpusExample(t, schema, ExampleFormatJSON)
			jsonSecond := generateCorpusExample(t, schema, ExampleFormatJSON)

			if !bytes.Equal(jsonFirst, jsonSecond) {
				t.Fatal("JSON examples are not deterministic")
			}

			yamlFirst := generateCorpusExample(t, schema, ExampleFormatYAML)
			yamlSecond := generateCorpusExample(t, schema, ExampleFormatYAML)

			if !bytes.Equal(yamlFirst, yamlSecond) {
				t.Fatal("YAML examples are not deterministic")
			}

			jsonValue := decodeCorpusInstance(t, jsonFirst, false)
			yamlValue := decodeCorpusInstance(t, yamlFirst, true)

			if !reflect.DeepEqual(jsonValue, yamlValue) {
				t.Fatalf("JSON and YAML examples differ: JSON=%#v YAML=%#v", jsonValue, yamlValue)
			}

			for _, templateName := range []string{"list", "table", "html"} {
				options := Options{TemplateName: templateName}

				first, err := Render(schema, options)
				if err != nil {
					t.Fatalf("Render(%s): %v", templateName, err)
				}

				second, err := Render(schema, options)
				if err != nil {
					t.Fatalf("Render(%s) second run: %v", templateName, err)
				}

				if first != second {
					t.Fatalf("%s document is not deterministic", templateName)
				}
			}
		})
	}
}

// TestIntegrationCorpusFullYAMLCommentsAreDeterministic checks repeatability of paragraph-preserving annotations.
func TestIntegrationCorpusFullYAMLCommentsAreDeterministic(t *testing.T) {
	t.Parallel()

	for _, fixture := range loadSchemaCorpus(t) {
		if fixture.Group != "integration" {
			continue
		}

		fixture := fixture
		t.Run(fixture.Name, func(t *testing.T) {
			t.Parallel()

			schema := fixture.readSchemaCorpusSchema(t)
			options := ExampleOptions{
				Format: ExampleFormatYAML,
				YAMLComments: &YAMLCommentPolicy{
					Spacing: YAMLCommentSpacingFull,
				},
			}

			first, err := GenerateExample(schema, options)
			if err != nil {
				t.Fatalf("generate full-spacing YAML example: %v", err)
			}

			second, err := GenerateExample(schema, options)
			if err != nil {
				t.Fatalf("generate full-spacing YAML example second run: %v", err)
			}

			if !bytes.Equal(first, second) {
				t.Fatal("full-spacing YAML comments are not deterministic")
			}

			if err := validateGeneratedYAML(schema, first); err != nil {
				t.Fatalf("validate full-spacing YAML example: %v", err)
			}

			renderOptions := Options{TemplateName: "list", Example: &options}

			documentFirst, err := Render(schema, renderOptions)
			if err != nil {
				t.Fatalf("render full-spacing YAML document: %v", err)
			}

			documentSecond, err := Render(schema, renderOptions)
			if err != nil {
				t.Fatalf("render full-spacing YAML document second run: %v", err)
			}

			if documentFirst != documentSecond {
				t.Fatal("full-spacing YAML document is not deterministic")
			}
		})
	}
}

// TestSchemaCorpusNegativeMaterialization checks expected failures for unsatisfiable or unsupported fixtures.
func TestSchemaCorpusNegativeMaterialization(t *testing.T) {
	t.Parallel()

	for _, fixture := range loadSchemaCorpus(t) {
		if fixture.Group != "negative" {
			continue
		}

		fixture := fixture
		t.Run(fixture.Name, func(t *testing.T) {
			t.Parallel()

			_, err := GenerateExample(fixture.readSchemaCorpusSchema(t), ExampleOptions{})
			if err == nil {
				t.Fatal("GenerateExample unexpectedly succeeded")
			}

			var detail *ExampleError

			if !errors.As(err, &detail) {
				t.Fatalf("error = %T %v, want ExampleError", err, err)
			}

			if fixture.Error == nil {
				t.Fatalf("negative case has no error expectation")
			}

			if detail.Code != fixture.Error.Code {
				t.Fatalf("code = %q, want %q", detail.Code, fixture.Error.Code)
			}

			if fixture.Error.Path != "" && detail.Path != fixture.Error.Path {
				t.Fatalf("path = %q, want %q", detail.Path, fixture.Error.Path)
			}
		})
	}
}

// generateCorpusExample generates a sample for a positive corpus case.
func generateCorpusExample(t *testing.T, schema []byte, format ExampleFormat) []byte {
	t.Helper()

	example, err := GenerateExample(schema, ExampleOptions{Format: format})
	if err != nil {
		t.Fatalf("GenerateExample(%s): %v", format, err)
	}

	return example
}

// decodeCorpusInstance normalizes JSON and YAML samples for validation.
func decodeCorpusInstance(t *testing.T, content []byte, isYAML bool) any {
	t.Helper()

	var (
		value any
		err   error
	)

	if isYAML {
		err = yaml.Unmarshal(content, &value)
	} else {
		err = json.Unmarshal(content, &value)
	}

	if err != nil {
		t.Fatalf("decode %s instance: %v", map[bool]string{true: "YAML", false: "JSON"}[isYAML], err)
	}

	canonical, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("canonicalize instance: %v", err)
	}

	if err := json.Unmarshal(canonical, &value); err != nil {
		t.Fatalf("decode canonical instance: %v", err)
	}

	return value
}
