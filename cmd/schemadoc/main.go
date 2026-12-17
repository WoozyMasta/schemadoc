// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

// schemadoc generates CommonMark docs from JSON Schema.
package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/woozymasta/flags"
)

var (
	// Version identifies the release or a development build.
	Version = "dev"
	// Commit records the revision supplied by the linker.
	Commit = "unknown"
	// BuildTime holds the build timestamp in UTC when available.
	BuildTime time.Time
	// URL identifies the project in generated documentation.
	URL = "https://github.com/woozymasta/schemadoc"
	// _buildTime receives the RFC 3339 timestamp from the linker.
	_buildTime string
)

// cliRunner executes CLI operations with custom IO streams.
type cliRunner struct {
	configPath  string        // Build input reserved against output aliases.
	outputs     *buildOutputs // Pending artifacts for one build job.
	stdin       io.Reader     // input stream for piped schemas
	stdout      io.Writer     // destination for requested output
	stderr      io.Writer     // diagnostic and progress stream
	programName string        // executable name used in help text
}

// init parses the optional build timestamp without failing local builds.
func init() {
	if _buildTime == "" {
		return
	}

	parsed, err := time.Parse(time.RFC3339, _buildTime)
	if err != nil {
		return
	}

	BuildTime = parsed.UTC()
}

// main connects the command runner to the process streams and exit status.
func main() {
	os.Exit(runWithIO(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// runWithIO executes CLI logic with custom stdin, for tests.
func runWithIO(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	programName := strings.TrimSpace(os.Args[0])
	if programName == "" {
		programName = "schemadoc"
	}

	programName = filepath.Base(programName)
	runner := cliRunner{
		programName: programName,
		stdin:       stdin,
		stdout:      stdout,
		stderr:      stderr,
	}
	options := &cliOptions{
		ModuleToSchema:   moduleToSchemaCommand{runner: &runner},
		ModuleToJSON:     moduleToJSONCommand{runner: &runner},
		ModuleToYAML:     moduleToYAMLCommand{runner: &runner},
		SchemaToJSON:     schemaToJSONCommand{runner: &runner},
		SchemaToYAML:     schemaToYAMLCommand{runner: &runner},
		Config:           configCommand{runner: &runner},
		Template:         templateCommand{runner: &runner},
		ModuleToMarkdown: moduleToMarkdownCommand{runner: &runner},
		SchemaToDoc:      schemaToDocCommand{runner: &runner},
		SchemaMerge:      schemaMergeCommand{runner: &runner},
		Build:            buildCommand{runner: &runner},
	}

	parser := flags.NewParser(
		options,
		flags.HelpFlag|
			flags.HelpCommand|
			flags.VersionCommand|
			flags.CompletionCommand|
			flags.DocsCommand|
			flags.KeepDescriptionWhitespace|
			flags.PrintHelpOnInputErrors|
			flags.ShowRepeatableInHelp|
			flags.DetectShellFlagStyle|
			flags.DetectShellEnvStyle,
	)
	parser.NamespaceDelimiter = "-"
	parser.Name = runner.programName

	fields := flags.VersionFieldsCore
	if BuildTime.IsZero() {
		fields &^= flags.VersionFieldBuilt
	}

	parser.SetVersionFields(fields)
	parser.SetVersionInfo(flags.VersionInfo{
		File:         os.Args[0],
		Version:      Version,
		Revision:     Commit,
		RevisionTime: BuildTime,
		URL:          URL,
	})

	if err := parser.EnsureBuiltinCommands(); err != nil {
		writeCLIError(runner.stderr, err)

		return 1
	}

	configureDescriptions(parser, options)

	_, err := parser.ParseArgs(args)
	if err == nil {
		return 0
	}

	if flagErr, ok := errors.AsType[*flags.Error](err); ok {
		if flagErr.Type == flags.ErrHelp || flagErr.Type == flags.ErrVersion {
			writeCLIError(runner.stdout, err)

			return 0
		}

		writeCLIError(runner.stderr, err)

		return 2
	}

	writeCLIError(runner.stderr, err)

	return 1
}
