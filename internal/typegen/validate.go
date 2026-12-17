// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/internal/pointer"
)

// validateSchema checks the emitted document,
// then verifies annotations that the metaschema
// intentionally accepts regardless of the declared value type.
func (b *builder) validateSchema(data []byte) error {
	var root map[string]any

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	if err := decoder.Decode(&root); err != nil {
		return err
	}

	defs, _ := root["$defs"].(map[string]any)
	linkItemConstraints(root, defs, nil, "")

	for _, def := range defs {
		linkItemConstraints(def, defs, nil, "")
	}

	compiler := jsonschema.NewCompiler()

	const resource = "urn:schemadoc:generated"

	if err := compiler.AddResource(resource, root); err != nil {
		return err
	}

	if _, err := compiler.Compile(resource); err != nil {
		return fmt.Errorf("%w: %w", goschema.ErrInvalidSchema, err)
	}

	for _, name := range slices.Sorted(maps.Keys(defs)) {
		if err := b.checkSamples(compiler, resource, defs[name], []string{"$defs", name}); err != nil {
			return err
		}
	}

	return b.checkSamples(compiler, resource, root, nil)
}

// linkItemConstraints augments the validation copy only.
// Compiling a field's items in isolation would otherwise ignore constraints inherited via its parent.
func linkItemConstraints(raw any, defs map[string]any, base map[string]any, inherited string) {
	node, ok := raw.(map[string]any)
	if !ok {
		return
	}

	if inherited != "" {
		all, _ := node["allOf"].([]any)
		node["allOf"] = append(all, map[string]any{"$ref": inherited})
	}

	if item, ok := node["items"].(map[string]any); ok {
		ref, _ := node["$ref"].(string)
		if ref == "" {
			ref, _ = base["$ref"].(string)
		}

		if ref != "" {
			if parts, err := pointer.Fragment(ref); err == nil && len(parts) == 2 && parts[0] == "$defs" {
				inherited = ref
				base, _ = defs[parts[1]].(map[string]any)
			}
		}

		child, _ := base["items"].(map[string]any)
		if child != nil && inherited != "" {
			inherited += "/items"
		} else {
			inherited = ""
		}

		linkItemConstraints(item, defs, child, inherited)
	}

	children, _ := node["properties"].(map[string]any)
	for _, child := range children {
		linkItemConstraints(child, defs, nil, "")
	}

	branches, _ := node["anyOf"].([]any)
	for _, branch := range branches {
		linkItemConstraints(branch, defs, nil, "")
	}
}

// checkSamples walks declared properties and items once,
// leaving reference evaluation to the validator
// so recursive definitions cannot loop here.
func (b *builder) checkSamples(c *jsonschema.Compiler, resource string, raw any, path []string) error {
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil
	}

	for _, key := range []string{"default", "examples", "const", "enum"} {
		item, found := obj[key]
		if !found {
			continue
		}

		values := []any{item}
		if key == "examples" || key == "enum" {
			values, _ = item.([]any)
		}

		ref := pointer.Reference(path...)

		compiled, err := c.Compile(resource + ref)
		if err != nil {
			return fmt.Errorf("%w: %s: %w", goschema.ErrInvalidSchema, ref, err)
		}

		var failure error

		for _, v := range values {
			failure = compiled.Validate(v)
			// An enum needs an intersection. Every supplied example must be usable.
			if key == "enum" && failure == nil || key != "enum" && failure != nil {
				break
			}
		}

		if failure != nil {
			if len(path) >= 2 && path[0] == "properties" {
				path = append([]string{"$defs", b.options.Type}, path...)
			}

			if len(path) < 4 || path[2] != "properties" {
				return fmt.Errorf("%w: %s/%s: %w", goschema.ErrInvalidFieldTag, ref, key, failure)
			}

			code := goschema.CodeInvalidSample
			if key == "const" || key == "enum" {
				code = goschema.CodeImpossibleConstraint
			}

			pos := b.positions[pointer.Reference(path[:4]...)]

			return &goschema.FieldError{
				Code:       code,
				Path:       ref + "/" + key,
				Keyword:    key,
				Definition: path[1],
				Property:   path[3],
				Position:   b.source.fset.Position(pos),
				Err:        fmt.Errorf("%s/%s: %w", ref, key, failure),
			}
		}
	}

	children, _ := obj["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(children)) {
		if err := b.checkSamples(c, resource, children[name], append(path, "properties", name)); err != nil {
			return err
		}
	}

	branches, _ := obj["anyOf"].([]any)
	for i, branch := range branches {
		if err := b.checkSamples(c, resource, branch, append(path, "anyOf", strconv.Itoa(i))); err != nil {
			return err
		}
	}

	return b.checkSamples(c, resource, obj["items"], append(path, "items"))
}
