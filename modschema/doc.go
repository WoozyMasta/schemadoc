// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

/*
Package modschema derives JSON Schema from type-checked Go source, including package main.
It never runs model initializers or calls model methods.
The Go toolchain may resolve dependencies and invoke build tools. Use trusted sources.

Use [Generate] for a single request.
A [Generator] keeps package snapshots until [Generator.Reset].
Reset the cache after editing the source.
[GenerateDocument] returns an editable schema.
[FromType] accepts an already checked Go type and shares
[github.com/woozymasta/schemadoc/goschema.Policy] with runtime reflection.
*/
package modschema
