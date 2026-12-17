// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"errors"
	"math"

	"golang.org/x/sys/windows"
)

// testProcessRunning checks the original process without signalling an unrelated PID.
func testProcessRunning(pid int) bool {
	if pid <= 0 || int64(pid) > math.MaxUint32 {
		return false
	}

	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return !errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}

	defer func() { _ = windows.CloseHandle(process) }()

	status, err := windows.WaitForSingleObject(process, 0)

	return err != nil || status == uint32(windows.WAIT_TIMEOUT)
}
