// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package merge

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/woozymasta/schemadoc/internal/schemacodec"
)

// Decode decodes schema bytes in selected format.
func Decode(content []byte, format string) (any, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case FormatJSON:
		return schemacodec.DecodeJSON(content)

	case FormatYAML:
		return schemacodec.DecodeYAML(content)

	default:
		return nil, fmt.Errorf("unsupported input format %q", format)
	}
}

// DecodeFile decodes JSON or YAML schema file into dynamic node tree.
func DecodeFile(path string) (any, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read schema %q: %w", path, err)
	}

	extension := strings.ToLower(filepath.Ext(path))
	switch extension {
	case ".json":
		return schemacodec.DecodeJSON(content)

	case ".yaml", ".yml":
		return schemacodec.DecodeYAML(content)

	default:
		node, decodeErr := schemacodec.DecodeJSON(content)
		if decodeErr == nil {
			return node, nil
		}

		node, decodeErr = schemacodec.DecodeYAML(content)
		if decodeErr == nil {
			return node, nil
		}

		return nil, fmt.Errorf("decode schema %q: unsupported format", path)
	}
}

// Encode encodes schema node in selected output format.
func Encode(node any, format string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case FormatYAML:
		return schemacodec.EncodeYAML(node)

	case "", FormatJSON:
		encoded, err := json.MarshalIndent(node, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("encode json: %w", err)
		}

		return append(encoded, '\n'), nil

	default:
		return nil, fmt.Errorf("unsupported output format %q", format)
	}
}
