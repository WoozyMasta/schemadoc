// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

// propertyOverrides accepts only literal name dispatch and typed nil conversions.
// Arbitrary custom methods cannot be evaluated safely by a source analyzer.
func (b *builder) propertyOverrides(named *types.Named) (map[string]types.Type, error) {
	if named == nil {
		return nil, nil
	}

	hook := b.source.hooks[named.Obj()]
	method := hook.method

	if method == nil {
		return nil, nil
	}

	unsupported := func() (map[string]types.Type, error) {
		return nil, fmt.Errorf(
			"%s: unsupported JSONSchemaProperty on %s: use literal field names and typed nil returns",
			b.source.fset.Position(method.Pos()), named,
		)
	}
	if method.Body == nil ||
		method.Type.Params.NumFields() != 1 ||
		len(method.Type.Params.List[0].Names) != 1 {
		return unsupported()
	}

	param := method.Type.Params.List[0].Names[0].Name
	result := make(map[string]types.Type)
	matches := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)

		return ok && id.Name == param
	}
	add := func(key ast.Expr, body []ast.Stmt) bool {
		if len(body) != 1 {
			return false
		}

		ret, ok := body[0].(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			return false
		}

		info := hook.info
		if key == nil {
			return info.Types[ret.Results[0]].IsNil()
		}

		value := info.Types[key].Value
		if value == nil || value.Kind() != constant.String {
			return false
		}

		call, ok := ret.Results[0].(*ast.CallExpr)
		if !ok ||
			len(call.Args) != 1 ||
			!info.Types[call.Fun].IsType() ||
			!info.Types[call.Args[0]].IsNil() {
			return false
		}

		name := constant.StringVal(value)
		if _, exists := result[name]; exists {
			return false
		}

		result[name] = info.TypeOf(call)

		return true
	}

	for i, statement := range method.Body.List {
		switch stmt := statement.(type) {
		case *ast.SwitchStmt:
			if i != 0 || stmt.Init != nil || !matches(stmt.Tag) {
				return unsupported()
			}

			for _, c := range stmt.Body.List {
				clause := c.(*ast.CaseClause)
				if len(clause.List) == 0 &&
					(i != len(method.Body.List)-1 || !add(nil, clause.Body)) {
					return unsupported()
				}

				for _, key := range clause.List {
					if !add(key, clause.Body) {
						return unsupported()
					}
				}
			}

		case *ast.IfStmt:
			cond, ok := stmt.Cond.(*ast.BinaryExpr)
			if !ok ||
				stmt.Init != nil ||
				stmt.Else != nil ||
				cond.Op != token.EQL ||
				!matches(cond.X) ||
				!add(cond.Y, stmt.Body.List) {
				return unsupported()
			}

		case *ast.ReturnStmt:
			if i != len(method.Body.List)-1 || !add(nil, []ast.Stmt{stmt}) {
				return unsupported()
			}

		default:
			return unsupported()
		}
	}

	return result, nil
}
