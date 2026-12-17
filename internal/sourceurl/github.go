// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// Package sourceurl derives repository links from schema identifiers.
package sourceurl

import (
	"path"
	"strings"
)

// RawFile builds raw GitHub URL for source schema file when possible.
func RawFile(schemaID, sourcePath string) string {
	return buildGitHubFileURL(schemaID, sourcePath, true)
}

// Browser builds browser-friendly GitHub file URL when possible.
func Browser(schemaID, sourcePath string) string {
	return buildGitHubFileURL(schemaID, sourcePath, false)
}

// buildGitHubFileURL builds GitHub file URL using HEAD for default branch.
func buildGitHubFileURL(schemaID, sourcePath string, raw bool) string {
	sourcePath = strings.TrimSpace(sourcePath)
	if sourcePath == "" || sourcePath == "(memory)" {
		return ""
	}

	if strings.Contains(sourcePath, ":\\") || strings.HasPrefix(sourcePath, "/") {
		return ""
	}

	schemaID = strings.TrimSpace(schemaID)
	if schemaID == "" {
		return ""
	}

	owner, repo, ok := parseGitHubOwnerRepo(schemaID)
	if !ok {
		return ""
	}

	sourcePath = strings.ReplaceAll(sourcePath, "\\", "/")
	sourcePath = strings.TrimPrefix(path.Clean("/"+sourcePath), "/")

	if sourcePath == "" || sourcePath == "." {
		return ""
	}

	if raw {
		return "https://raw.githubusercontent.com/" + owner + "/" + repo + "/HEAD/" + sourcePath
	}

	return "https://github.com/" + owner + "/" + repo + "/blob/HEAD/" + sourcePath
}

// parseGitHubOwnerRepo extracts owner/repo from common GitHub URL forms.
func parseGitHubOwnerRepo(schemaID string) (string, string, bool) {
	schemaID = strings.TrimSpace(schemaID)
	if schemaID == "" {
		return "", "", false
	}

	var (
		rest string
		ok   bool
	)

	for _, prefix := range []string{
		"https://github.com/",
		"http://github.com/",
		"github.com/",
	} {
		rest, ok = cutPrefixFold(schemaID, prefix)
		if ok {
			break
		}
	}

	if !ok {
		return "", "", false
	}

	rest = strings.Trim(rest, "/")
	if rest == "" {
		return "", "", false
	}

	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		return "", "", false
	}

	owner := strings.TrimSpace(parts[0])
	repo := strings.TrimSpace(parts[1])

	if owner == "" || repo == "" {
		return "", "", false
	}

	return owner, repo, true
}

// cutPrefixFold removes prefix when it matches case-insensitively.
func cutPrefixFold(value, prefix string) (string, bool) {
	if len(value) < len(prefix) {
		return "", false
	}

	if !strings.EqualFold(value[:len(prefix)], prefix) {
		return "", false
	}

	return value[len(prefix):], true
}
