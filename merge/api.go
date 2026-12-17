// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package merge

import "fmt"

// Apply executes actions over one in-memory schema root and returns merged root.
func Apply(root any, actions []Action, options ApplyOptions) (any, error) {
	workingRoot, err := cloneNode(root)
	if err != nil {
		return nil, fmt.Errorf("clone root: %w", err)
	}

	for index := range actions {
		action, err := normalizeAction(index, actions[index])
		if err != nil {
			return nil, err
		}

		if err := applyAction(&workingRoot, action, options.Loader); err != nil {
			return nil, err
		}
	}

	if options.PruneUnreachableDefs {
		if err := pruneUnreachableDefs(&workingRoot); err != nil {
			return nil, err
		}
	} else if len(actions) > 0 {
		if _, err := reachableDefinitions(workingRoot, false); err != nil {
			return nil, err
		}
	}

	return workingRoot, nil
}

// File loads one source schema file and executes actions over it.
func File(
	sourcePath string,
	actions []Action,
	options ApplyOptions,
) (any, error) {
	if sourcePath == "" {
		return nil, ErrSourcePathRequired
	}

	root, err := options.Loader.load(sourcePath)
	if err != nil {
		return nil, err
	}

	return Apply(root, actions, options)
}

// load uses the filesystem when the caller provides no custom resolver.
func (loader SourceLoader) load(path string) (any, error) {
	if loader == nil {
		return DecodeFile(path)
	}

	return loader(path)
}
