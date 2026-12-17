// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

//go:build !unix && !windows

package modschema

// testProcessRunning is unused on platforms without process-tree assertions.
func testProcessRunning(_ int) bool { return false }
