// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import "errors"

var (
	// ErrInvalidModuleFile reports missing or invalid Go module syntax.
	ErrInvalidModuleFile = errors.New("invalid Go module file")

	// ErrInvalidCommentMode reports an unsupported Go comment mode.
	ErrInvalidCommentMode = errors.New("invalid comment mode")
)
