// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package modschema_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/woozymasta/schemadoc/goschema"
	"github.com/woozymasta/schemadoc/modschema"
	"github.com/woozymasta/schemadoc/reflectschema"
	"github.com/woozymasta/schemadoc/testdata/wire"
)

// TestFrontendParity compares the same checked and runtime model, excluding source comments.
func TestFrontendParity(t *testing.T) {
	t.Parallel()

	fromSource, err := modschema.GenerateDocument(t.Context(), modschema.Source{
		Module:  "..",
		Package: "github.com/woozymasta/schemadoc/testdata/wire",
		Options: goschema.Options{Type: "Config"},
	})
	if err != nil {
		t.Fatal(err)
	}

	fromRuntime, err := reflectschema.FromType(reflect.TypeFor[wire.Config]())
	if err != nil {
		t.Fatal(err)
	}

	for _, def := range fromSource.Defs {
		def.Description = ""
	}

	want, err := json.Marshal(fromSource)
	if err != nil {
		t.Fatal(err)
	}

	got, err := json.Marshal(fromRuntime)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(want, got) {
		t.Fatalf("source %s\nruntime %s", want, got)
	}
}

// BenchmarkSourceSnapshot measures the same model with a warm package cache.
func BenchmarkSourceSnapshot(b *testing.B) {
	g := new(modschema.Generator)

	options := modschema.Source{
		Module:  "..",
		Package: "github.com/woozymasta/schemadoc/testdata/wire",
		Options: goschema.Options{Type: "Config"},
	}
	if _, err := g.GenerateDocument(b.Context(), options); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()

	for b.Loop() {
		if _, err := g.GenerateDocument(b.Context(), options); err != nil {
			b.Fatal(err)
		}
	}
}
