// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package merge

const (
	// FormatJSON selects JSON output format.
	FormatJSON = "json"
	// FormatYAML selects YAML output format.
	FormatYAML = "yaml"
	// ArrayOpReplace replaces destination array with source array.
	ArrayOpReplace ArrayOp = "replace"
	// ArrayOpAppend appends source items to destination array.
	ArrayOpAppend ArrayOp = "append"
	// ArrayOpAppendUnique appends only missing source items.
	ArrayOpAppendUnique ArrayOp = "append-unique"
	// ObjectOpMerge recursively merges object fields.
	ObjectOpMerge ObjectOp = "merge"
	// ObjectOpReplace fully replaces destination object.
	ObjectOpReplace ObjectOp = "replace"
	// NodeOpReplace replaces target node.
	NodeOpReplace NodeOp = "replace"
	// NodeOpMerge deep-merges target object node.
	NodeOpMerge NodeOp = "merge"
	// NodeOpMergeDefs merges object fields into target object.
	NodeOpMergeDefs NodeOp = "merge-defs"
)

// NodeOp selects how an action updates its target.
type NodeOp string

// ObjectOp controls nested object collisions during a merge.
type ObjectOp string

// ArrayOp controls nested array collisions during a merge.
type ArrayOp string

// Action describes one merge operation.
type Action struct {
	// Type selects node operation: replace, merge, or merge-defs.
	Type NodeOp

	// SourcePath is source schema file path.
	//
	// When Source is provided, SourcePath is optional.
	SourcePath string

	// Source is optional in-memory source document.
	//
	// When set, merge reads source node from this value and ignores SourcePath.
	Source any `json:"-" yaml:"-"`

	// SourcePointer points to source node in source schema.
	//
	// Empty value selects root node.
	SourcePointer string

	// TargetPointer points to destination node in target schema.
	//
	// Empty value selects root node.
	TargetPointer string

	// ObjectOp configures object merge mode.
	ObjectOp ObjectOp

	// ArrayOp configures array merge mode.
	ArrayOp ArrayOp
}

// SourceLoader resolves a path to a decoded JSON-compatible value.
// A nil loader reads files through DecodeFile.
type SourceLoader func(path string) (any, error)

// ApplyOptions controls source loading and definition pruning.
type ApplyOptions struct {
	// Loader loads source documents for actions that use SourcePath.
	//
	// When nil, DecodeFile is used.
	Loader SourceLoader

	// PruneUnreachableDefs removes defs not reachable by internal refs.
	PruneUnreachableDefs bool
}
