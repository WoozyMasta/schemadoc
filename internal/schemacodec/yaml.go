// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// Package schemacodec preserves numeric literals across JSON and YAML schemas.
package schemacodec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// DecodeYAML accepts one document and retains the spelling of numeric literals.
func DecodeYAML(content []byte) (any, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(content))

	var doc, extra yaml.Node

	if err := decoder.Decode(&doc); err != nil {
		return nil, err
	}

	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, err
		}

		return nil, errors.New("expected a single YAML schema document")
	}

	return value(doc.Content[0])
}

// EncodeYAML writes JSON numbers as numeric YAML scalars without rounding.
func EncodeYAML(node any) ([]byte, error) {
	normalized, err := normalizeJSONNumbersForYAML(node)
	if err != nil {
		return nil, fmt.Errorf("normalize yaml numbers: %w", err)
	}

	encoded, err := yaml.Marshal(normalized)
	if err != nil {
		return nil, fmt.Errorf("encode yaml: %w", err)
	}

	return encoded, nil
}

// value uses node tags so date-like strings never pass through time.Time.
func value(node *yaml.Node) (any, error) {
	switch node.Kind {
	case yaml.MappingNode:
		out := make(map[string]any, len(node.Content)/2)
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode || key.ShortTag() == "!!merge" {
				return nil, fmt.Errorf("line %d: expected a scalar schema key", key.Line)
			}

			if _, found := out[key.Value]; found {
				return nil, fmt.Errorf("line %d: duplicate key %q", key.Line, key.Value)
			}

			v, err := value(node.Content[i+1])
			if err != nil {
				return nil, err
			}

			out[key.Value] = v
		}

		return out, nil

	case yaml.SequenceNode:
		out := make([]any, len(node.Content))
		for i, child := range node.Content {
			v, err := value(child)
			if err != nil {
				return nil, err
			}

			out[i] = v
		}

		return out, nil

	case yaml.ScalarNode:
		switch node.ShortTag() {
		case "!!int", "!!float":
			number := json.Number(node.Value)
			if _, err := json.Marshal(number); err != nil || node.Value == "" {
				return nil, fmt.Errorf("line %d: expected a JSON number, got %q", node.Line, node.Value)
			}

			return number, nil

		case "!!str", "!!timestamp":
			return node.Value, nil

		case "!!null", "!!bool":
			var result any

			if err := node.Decode(&result); err != nil {
				return nil, err
			}

			return result, nil
		}
	}

	return nil, fmt.Errorf("line %d: unsupported schema value %q", node.Line, node.ShortTag())
}

// normalizeJSONNumbersForYAML keeps json.Number values numeric
// without converting their lexical representation through float64.
func normalizeJSONNumbersForYAML(node any) (any, error) {
	switch typed := node.(type) {
	case json.Number:
		if _, err := json.Marshal(typed); err != nil {
			return nil, err
		}

		tag := "!!float"
		if !strings.ContainsAny(typed.String(), ".eE") {
			tag = "!!int"
		}

		return &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   tag,
			Value: typed.String(),
		}, nil

	case map[string]any:
		normalized := make(map[string]any, len(typed))
		for key, value := range typed {
			item, err := normalizeJSONNumbersForYAML(value)
			if err != nil {
				return nil, err
			}

			normalized[key] = item
		}

		return normalized, nil

	case []any:
		normalized := make([]any, len(typed))
		for index, value := range typed {
			item, err := normalizeJSONNumbersForYAML(value)
			if err != nil {
				return nil, err
			}

			normalized[index] = item
		}

		return normalized, nil

	default:
		return node, nil
	}
}
