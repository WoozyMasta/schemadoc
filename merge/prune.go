// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package merge

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/woozymasta/schemadoc/internal/pointer"
)

// pruneUnreachableDefs removes entries in $defs not reachable by refs.
func pruneUnreachableDefs(root *any) error {
	rootObject, ok := (*root).(map[string]any)
	if !ok {
		return fmt.Errorf("prune defs: %w, got %T", ErrExpectedObject, *root)
	}

	defsNode, exists := rootObject["$defs"]
	if !exists {
		_, err := reachableDefinitions(rootObject, false)

		return err
	}

	defsObject, ok := defsNode.(map[string]any)
	if !ok {
		return fmt.Errorf("prune defs: $defs: %w, got %T", ErrExpectedObject, defsNode)
	}

	reachable, err := reachableDefinitions(rootObject, true)
	if err != nil || reachable == nil {
		return err
	}

	for name := range defsObject {
		if reachable[name] {
			continue
		}

		delete(defsObject, name)
	}

	return nil
}

// reachableDefinitions follows local pointer targets even outside known schema keywords.
// A nil set means pruning would require resolving another resource.
func reachableDefinitions(root any, prune bool) (map[string]bool, error) {
	object, _ := root.(map[string]any)
	id, _ := object["$id"].(string)

	base, err := url.Parse(id)
	if err != nil {
		return nil, fmt.Errorf("invalid schema ID: %w", err)
	}

	base.Fragment, base.RawFragment = "", ""
	keep := make(map[string]bool)
	seen := map[string]bool{"": true}

	var pending []map[string]any

	opaque := false
	onResource := func() { opaque = true }

	visit := func(node map[string]any, key string) error {
		ref := node[key].(string)

		path, local, err := localSchemaPath(base, ref)
		if err != nil {
			return err
		}

		if !local || path == "/$defs" {
			opaque = true

			return nil
		}

		if seen[path] {
			return nil
		}

		seen[path] = true

		target, err := nodeAtPointer(root, path)
		if err != nil {
			return fmt.Errorf("unresolved reference %q: %w", ref, err)
		}

		switch value := target.(type) {
		case bool:
			// Boolean schemas have no outgoing references.

		case map[string]any:
			pending = append(pending, value)

		default:
			return fmt.Errorf("reference %q targets %T, expected a schema", ref, target)
		}

		if prune && strings.HasPrefix(path, "/$defs/") {
			parts, err := pointer.Tokens(path)
			if err != nil {
				return err
			}

			// Keeping a subpath retains its entire definition, including sibling links.
			if !keep[parts[1]] && len(parts) > 2 {
				defs, _ := object["$defs"].(map[string]any)
				if owner, ok := defs[parts[1]].(map[string]any); ok {
					pending = append(pending, owner)
				}
			}

			keep[parts[1]] = true
		}

		return nil
	}

	if err := pointer.WalkResource(root, prune, visit, onResource); err != nil {
		return nil, err
	}

	for len(pending) > 0 {
		current := pending[0]
		pending = pending[1:]

		if id, _ := current["$id"].(string); id != "" {
			opaque = true

			continue
		}

		if err := pointer.WalkResource(current, false, visit, onResource); err != nil {
			return nil, err
		}
	}

	if opaque {
		return nil, nil
	}

	return keep, nil
}

// localSchemaPath resolves the URI before decoding its JSON Pointer fragment.
func localSchemaPath(base *url.URL, ref string) (string, bool, error) {
	resource, fragment, _ := strings.Cut(ref, "#")
	if resource != "" {
		target, err := base.Parse(resource)
		if err != nil {
			return "", false, fmt.Errorf("invalid reference %q: %w", ref, err)
		}

		if target.String() != base.String() {
			return "", false, nil
		}
	}

	path, err := url.PathUnescape(fragment)
	if err != nil {
		return "", false, fmt.Errorf("invalid reference %q: %w", ref, err)
	}

	return path, path == "" || strings.HasPrefix(path, "/"), nil
}
