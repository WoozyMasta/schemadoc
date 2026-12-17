// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woozymasta/schemadoc/goschema"
)

// TestResolveTarget_Local resolves the package from a local go.mod.
func TestResolveTarget_Local(t *testing.T) {
	t.Parallel()

	moduleDir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(moduleDir, "go.mod"),
		[]byte("module github.com/acme/local\n\ngo 1.25.0\n"),
		0o600,
	); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}

	target, err := resolveTarget(&Source{
		Module:  moduleDir,
		Options: goschema.Options{Type: "Config"},
	})
	if err != nil {
		t.Fatalf("resolveTarget() error = %v", err)
	}

	if target.Source != moduleSourceLocal {
		t.Fatalf("Source=%q, want %q", target.Source, moduleSourceLocal)
	}

	if target.ModulePath != "github.com/acme/local" {
		t.Fatalf("ModulePath=%q, want %q", target.ModulePath, "github.com/acme/local")
	}

	if target.PackagePath != "github.com/acme/local" {
		t.Fatalf("PackagePath=%q, want %q", target.PackagePath, "github.com/acme/local")
	}
}

// TestResolveTarget_RemoteValidation checks versioned module references.
func TestResolveTarget_RemoteValidation(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		options     Source
		wantErrPart string
		wantSource  string
	}{
		{
			name: "remote no version",
			options: Source{
				Module:  "github.com/acme/project",
				Options: goschema.Options{Type: "Config"},
			},
			wantErrPart: "must include explicit version",
		},
		{
			name: "invalid module token",
			options: Source{
				Module:  "mymod",
				Options: goschema.Options{Type: "Config"},
			},
			wantErrPart: "not found on disk and is not valid remote module reference",
		},
		{
			name: "versioned remote",
			options: Source{
				Module:  "github.com/acme/project@v1.2.3",
				Options: goschema.Options{Type: "Config"},
			},
			wantSource: moduleSourceRemote,
		},
	}

	for index := range testCases {
		testCase := testCases[index]
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			target, err := resolveTarget(&testCase.options)
			if testCase.wantErrPart != "" {
				if err == nil {
					t.Fatalf("resolveTarget() error = nil, want contains %q", testCase.wantErrPart)
				}

				if !strings.Contains(err.Error(), testCase.wantErrPart) {
					t.Fatalf("resolveTarget() error = %q, want contains %q", err.Error(), testCase.wantErrPart)
				}

				return
			}

			if err != nil {
				t.Fatalf("resolveTarget() error = %v", err)
			}

			if target.Source != testCase.wantSource {
				t.Fatalf("Source=%q, want %q", target.Source, testCase.wantSource)
			}
		})
	}
}

// TestGenerateMainPackage checks source loading for an executable package.
func TestGenerateMainPackage(t *testing.T) {
	t.Parallel()

	moduleDir := t.TempDir()
	mainSource := `package main

type Config struct {
	Name string "json:\"name\""
}
`

	if err := os.WriteFile(
		filepath.Join(moduleDir, "go.mod"),
		[]byte("module github.com/acme/mainapp\n\ngo 1.25.0\n"),
		0o600,
	); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}

	if err := os.WriteFile(
		filepath.Join(moduleDir, "main.go"),
		[]byte(mainSource),
		0o600,
	); err != nil {
		t.Fatalf("write main.go: %v", err)
	}

	_, _, err := Generate(t.Context(), Source{
		Module:  moduleDir,
		Options: goschema.Options{Type: "Config"},
	})
	if err != nil {
		t.Fatal(err)
	}
}
