// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// Package typegen builds schemas from checked Go types and optional source metadata.
package typegen

import (
	"go/ast"
	"go/doc"
	"go/token"
	"go/types"
	"strings"
)

// Source keeps declaration comments and static overrides with their type information.
type Source struct {
	pkg           *types.Package                   // Root package for name resolution.
	fset          *token.FileSet                   // Source positions for diagnostics.
	comments      map[token.Pos]string             // Declaration documentation keyed by identifier position.
	hooks         map[*types.TypeName]propertyHook // Overrides from reachable module packages.
	PlainComments bool                             // Normalize descriptions for the current request.
}

// propertyHook retains the type information that owns the declaration's AST.
type propertyHook struct {
	method *ast.FuncDecl // JSONSchemaProperty declaration.
	info   *types.Info   // Expressions and constants in the declaring package.
}

// NewSource collects declaration metadata for a checked package.
func NewSource(pkg *types.Package, fset *token.FileSet) *Source {
	return &Source{
		pkg:      pkg,
		fset:     fset,
		comments: make(map[token.Pos]string),
		hooks:    make(map[*types.TypeName]propertyHook),
	}
}

// Path returns the import path of the root package.
func (s *Source) Path() string { return s.pkg.Path() }

// IndexFile uses token positions rather than names so unrelated fields cannot share comments.
func (s *Source) IndexFile(file *ast.File, info *types.Info) {
	var pkg doc.Package

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if t, ok := spec.(*ast.TypeSpec); ok {
					text := t.Doc.Text()
					if text == "" {
						text = d.Doc.Text()
					}

					s.comments[t.Name.Pos()] = pkg.Synopsis(text)
				}
			}

		case *ast.FuncDecl:
			if d.Name.Name == "JSONSchemaProperty" && d.Recv != nil {
				obj, ok := info.Defs[d.Name].(*types.Func)
				if ok {
					recv := obj.Signature().Recv().Type()
					if ptr, ok := recv.(*types.Pointer); ok {
						recv = ptr.Elem()
					}

					if named, ok := recv.(*types.Named); ok {
						s.hooks[named.Obj()] = propertyHook{method: d, info: info}
					}
				}
			}
		}
	}

	ast.Inspect(file, func(n ast.Node) bool {
		field, ok := n.(*ast.Field)
		if !ok {
			return true
		}

		text := field.Doc.Text()
		if text == "" {
			text = field.Comment.Text()
		}

		for _, id := range field.Names {
			s.comments[id.Pos()] = strings.TrimSpace(text)
		}

		return true
	})
}
