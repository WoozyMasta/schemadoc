// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemacodec

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// DecodeJSON decodes JSON bytes to dynamic node tree.
func DecodeJSON(content []byte) (any, error) {
	var node any

	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()

	if err := decoder.Decode(&node); err != nil {
		return nil, err
	}

	var extra any

	err := decoder.Decode(&extra)

	switch {
	case errors.Is(err, io.EOF):
		return node, nil

	case err == nil:
		return nil, errors.New("multiple JSON values")

	default:
		return nil, err
	}
}
