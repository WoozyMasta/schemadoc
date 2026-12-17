// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package pointer

// Walk visits schema keywords without interpreting instance data as schemas.
// A nested resource with its own identifier owns its local references.
func Walk(node any, skipDefs bool, visit func(map[string]any, string) error) error {
	return WalkResource(node, skipDefs, visit, nil)
}

// WalkResource also reports skipped resource boundaries to callers
// that need to know whether local reference analysis covers the entire document.
func WalkResource(
	node any,
	skipDefs bool,
	visit func(map[string]any, string) error,
	onResource func(),
) error {
	object, ok := node.(map[string]any)
	if !ok {
		return nil
	}

	for _, key := range []string{"$ref", "$dynamicRef", "$recursiveRef"} {
		if _, found := object[key].(string); found {
			if err := visit(object, key); err != nil {
				return err
			}
		}
	}

	child := func(value any) error {
		if sub, ok := value.(map[string]any); ok {
			if id, _ := sub["$id"].(string); id != "" {
				if onResource != nil {
					onResource()
				}

				return nil
			}
		}

		return WalkResource(value, false, visit, onResource)
	}

	for key, value := range object {
		switch key {
		case "properties", "patternProperties", "definitions", "$defs", "dependentSchemas", "dependencies":
			if key == "$defs" && skipDefs {
				continue
			}

			entries, _ := value.(map[string]any)
			for _, entry := range entries {
				if err := child(entry); err != nil {
					return err
				}
			}

		case "anyOf", "oneOf", "allOf", "prefixItems", "items":
			if list, ok := value.([]any); ok {
				for _, entry := range list {
					if err := child(entry); err != nil {
						return err
					}
				}
			} else if err := child(value); err != nil {
				return err
			}

		case "not", "if", "then", "else",
			"additionalProperties", "additionalItems",
			"contains", "propertyNames",
			"unevaluatedItems", "unevaluatedProperties",
			"contentSchema":
			if err := child(value); err != nil {
				return err
			}
		}
	}

	return nil
}
