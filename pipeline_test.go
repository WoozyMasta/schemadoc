// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemadoc_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/woozymasta/schemadoc"
	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/merge"
	"github.com/woozymasta/schemadoc/modschema"
	"github.com/woozymasta/schemadoc/testdata/wire"
)

// TestSourcePipeline exercises generic references through all consumers.
func TestSourcePipeline(t *testing.T) {
	t.Parallel()

	data, _, err := modschema.Generate(
		t.Context(),
		modschema.Source{
			Module:  ".",
			Package: "github.com/woozymasta/schemadoc/testdata/wire",
			Options: goschema.Options{Type: "Config"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	root, err := merge.Decode(data, merge.FormatJSON)
	if err != nil {
		t.Fatal(err)
	}

	pruned, err := merge.Apply(root, nil, merge.ApplyOptions{PruneUnreachableDefs: true})
	if err != nil {
		t.Fatal(err)
	}

	data, err = merge.Encode(pruned, merge.FormatJSON)
	if err != nil {
		t.Fatal(err)
	}

	doc, err := schemadoc.Render(data, schemadoc.Options{})
	if err != nil ||
		!strings.Contains(doc, "[`Box[int]`](#boxint)") ||
		!strings.Contains(doc, "Exactly one required") {
		t.Fatalf("render: %v\n%s", err, doc)
	}

	compiler := jsonschema.NewCompiler()

	const resource = "urn:pipeline"

	if err := compiler.AddResource(resource, pruned); err != nil {
		t.Fatal(err)
	}

	compiled, err := compiler.Compile(resource)
	if err != nil {
		t.Fatal(err)
	}

	model := wire.Config{
		Bytes: []wire.Byte{65},
		Rules: []wire.Rule{
			{Remove: []string{"key"}},
		},
	}

	encoded, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}

	var instance any

	if err := json.Unmarshal(encoded, &instance); err != nil {
		t.Fatal(err)
	}

	if err := compiled.Validate(instance); err != nil {
		t.Fatal(err)
	}

	generated, err := schemadoc.GenerateExample(data, schemadoc.ExampleOptions{})
	if err != nil {
		t.Fatal(err)
	}

	model = wire.Config{}
	if err := json.Unmarshal(generated, &model); err != nil {
		t.Fatalf("%v: %s", err, generated)
	}

	if len(model.Rules) != 2 {
		t.Fatalf("missing alternative: %s", generated)
	}
}

// TestDanglingReference rejects local definition links without a destination.
func TestDanglingReference(t *testing.T) {
	t.Parallel()

	if _, err := schemadoc.Render([]byte(`{"$ref":"#/$defs/Absent"}`), schemadoc.Options{}); err == nil {
		t.Fatal("missing reference accepted")
	}
}
