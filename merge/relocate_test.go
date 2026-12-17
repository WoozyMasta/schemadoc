// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package merge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImportLinks checks escaped references, literal data and transitive pruning.
func TestImportLinks(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "source.json")
	raw := `{
  "$defs": {
    "A": {
      "$ref": "#/$defs/B~1%5Bx%5D",
      "default": {
        "$ref": "#/$defs/Literal"
      }
    },
    "B/[x]": {
      "type": "number"
    },
    "Literal": true
  }
}`

	if err := os.WriteFile(src, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	root := map[string]any{
		"$defs": map[string]any{},
		"$ref":  "#/$defs/new_A",
	}

	actions, err := PlanImports(
		root,
		[]DefsImport{
			{
				SourcePath: src,
				Rename: DefsImportRename{
					Mode:  "prefix",
					Value: "new_",
				},
			},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	result, err := Apply(root, actions, ApplyOptions{PruneUnreachableDefs: true})
	if err != nil {
		t.Fatal(err)
	}

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"#/$defs/new_B~1%5Bx%5D", "new_B/[x]", "#/$defs/Literal"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing %s: %s", want, data)
		}
	}

	if strings.Contains(string(data), "new_Literal") {
		t.Fatalf("literal counted as link: %s", data)
	}
}

// TestPruneReferenceGraph covers indirect targets, cycles and resource boundaries.
func TestPruneReferenceGraph(t *testing.T) {
	t.Parallel()

	for _, ref := range []string{
		"#/components/schemas/A",
		"https://example.org/root#/$defs/B",
		"root#/%24defs/B",
		"#%2F$defs%2FB",
	} {
		root := map[string]any{
			"$id":  "https://example.org/root",
			"$ref": ref,
			"components": map[string]any{
				"schemas": map[string]any{
					"A": map[string]any{"$ref": "#/$defs/B"},
				},
			},
			"$defs": map[string]any{
				"B":      map[string]any{"$ref": "#/components/schemas/A"},
				"Unused": true,
			},
		}

		result, err := Apply(root, nil, ApplyOptions{PruneUnreachableDefs: true})
		if err != nil {
			t.Fatal(err)
		}

		defs := result.(map[string]any)["$defs"].(map[string]any)
		if len(defs) != 1 || defs["B"] == nil {
			t.Fatalf("%q retained %v", ref, defs)
		}
	}
}

// TestPruneInvalidTarget rejects missing pointers and non-schema values.
func TestPruneInvalidTarget(t *testing.T) {
	t.Parallel()

	for _, ref := range []string{
		"#/title",
		"#/missing",
		"https://example.org/root#/$defs/Missing",
	} {
		root := map[string]any{
			"$id":   "https://example.org/root",
			"$ref":  ref,
			"title": "text",
		}
		if _, err := Apply(root, nil, ApplyOptions{PruneUnreachableDefs: true}); err == nil {
			t.Fatalf("accepted %q", ref)
		}
	}
}

// TestPruneOpaqueReferences keeps possible targets outside local pointer resolution.
func TestPruneOpaqueReferences(t *testing.T) {
	t.Parallel()

	for _, ref := range []string{"#name", "child.json", "#/$defs"} {
		child := map[string]any{"$anchor": "name"}
		if ref == "child.json" {
			child["$id"] = ref
		}

		root := map[string]any{
			"$ref":  ref,
			"$defs": map[string]any{"Child": child},
		}

		result, err := Apply(root, nil, ApplyOptions{PruneUnreachableDefs: true})
		if err != nil {
			t.Fatal(err)
		}

		if len(result.(map[string]any)["$defs"].(map[string]any)) == 0 {
			t.Fatalf("lost possible target for %q", ref)
		}
	}
}

// TestPruneSubpath keeps references from siblings of a targeted subschema.
func TestPruneSubpath(t *testing.T) {
	t.Parallel()

	root := map[string]any{
		"$ref": "#/$defs/A/properties/item",
		"$defs": map[string]any{
			"A": map[string]any{
				"properties": map[string]any{
					"item":    false,
					"sibling": map[string]any{"$ref": "#/$defs/B"},
				},
			},
			"B": true,
			"C": false,
		},
	}

	result, err := Apply(root, nil, ApplyOptions{PruneUnreachableDefs: true})
	if err != nil {
		t.Fatal(err)
	}

	defs := result.(map[string]any)["$defs"].(map[string]any)
	if len(defs) != 2 || defs["A"] == nil || defs["B"] != true {
		t.Fatalf("unexpected definitions: %v", defs)
	}
}
