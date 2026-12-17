// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package schemadoc

import (
	"bytes"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// TestFormatDescriptionMarkdown checks paragraph and block formatting.
func TestFormatDescriptionMarkdown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "Go doc root unordered list",
			in: `Items:

  - one
  - two`,
			want: `Items:

* one
* two`,
		},
		{
			name: "nested unordered list",
			in:   "* parent\n  * child",
			want: "* parent\n  * child",
		},
		{
			name: "ordered list",
			in:   "1. one\n2. two",
			want: "1. one\n2. two",
		},
		{
			name: "inline Markdown is preserved",
			in:   "Use **strong**, _emphasis_, `inline code`, and [a link](https://example.test).",
			want: "Use **strong**, _emphasis_, `inline code`, and [a link](https://example.test).",
		},
		{
			name: "heading block quote table and HTML are preserved",
			in: `## Details

> Keep this value.

| Name | Value |
| --- | --- |
| A | B |

<details><summary>More</summary></details>`,
			want: `## Details

> Keep this value.

| Name | Value |
| --- | --- |
| A | B |

<details><summary>More</summary></details>`,
		},
		{
			name: "existing backtick fence",
			in:   "Example:\n\n```go\nfmt.Println(\"ok\")\n```",
			want: "Example:\n\n```go\nfmt.Println(\"ok\")\n```",
		},
		{
			name: "existing tilde fence",
			in:   "~~~yaml\nkey: value\n~~~",
			want: "~~~yaml\nkey: value\n~~~",
		},
		{
			name: "four space preformatted block",
			in: `Example:

    first := 1
    second := 2`,
			want: "Example:\n\n```\nfirst := 1\nsecond := 2\n```",
		},
		{
			name: "two space Go doc preformatted block",
			in: `Example:

  {
    "x-provider": "acme-cloud"
  }`,
			want: "Example:\n\n```\n{\n  \"x-provider\": \"acme-cloud\"\n}\n```",
		},
		{
			name: "preformatted block preserves blank lines and relative indentation",
			in: `Example:

  func main() {
    if enabled {
      run()
    }

    cleanup()
  }`,
			want: "Example:\n\n```\nfunc main() {\n  if enabled {\n    run()\n  }\n\n  cleanup()\n}\n```",
		},
		{
			name: "preformatted block chooses a safe fence",
			in:   "Example:\n\n  fmt.Println(\"```\")",
			want: "Example:\n\n````\nfmt.Println(\"```\")\n````",
		},
		{
			name: "paragraph after preformatted block",
			in: `Example:

  command --flag

Continue here.`,
			want: "Example:\n\n```\ncommand --flag\n```\n\nContinue here.",
		},
		{
			name: "preformatted block nested in a list item",
			in: `Items:

  - Run the command:

    command --flag

  - Check the output.`,
			want: "Items:\n\n* Run the command:\n\n  ```\n  command --flag\n  ```\n\n* Check the output.",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := formatDescriptionMarkdown(test.in, 80, "*")
			if got != test.want {
				t.Fatalf("formatDescriptionMarkdown() = %q, want %q", got, test.want)
			}

			assertMarkdownParses(t, got)
		})
	}
}

// TestFormatDescriptionMarkdownKeepsCodeBlocksIntact protects fenced content during prose wrapping.
func TestFormatDescriptionMarkdownKeepsCodeBlocksIntact(t *testing.T) {
	t.Parallel()

	input := `Shell:

  #!/bin/sh
  printf '%s\n' "$HOME"

YAML:

  ---
  key: value

SQL:

  SELECT id, name
  FROM users;`
	got := formatDescriptionMarkdown(input, 80, "*")
	assertMarkdownParses(t, got)

	source := []byte(got)
	document := goldmark.DefaultParser().Parse(text.NewReader(source))

	var blocks []string

	if err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if code, ok := node.(*ast.FencedCodeBlock); ok {
				blocks = append(blocks, string(code.Lines().Value(source)))
			}
		}

		return ast.WalkContinue, nil
	}); err != nil {
		t.Fatalf("walk Markdown AST: %v", err)
	}

	want := []string{"#!/bin/sh\nprintf '%s\\n' \"$HOME\"\n", "---\nkey: value\n", "SELECT id, name\nFROM users;\n"}
	if len(blocks) != len(want) {
		t.Fatalf("fenced code blocks = %d, want %d: %q", len(blocks), len(want), got)
	}

	for index := range want {
		if blocks[index] != want[index] {
			t.Fatalf("code block %d = %q, want %q", index, blocks[index], want[index])
		}
	}
}

// FuzzFormatDescriptionMarkdown exercises Markdown formatting on arbitrary input.
func FuzzFormatDescriptionMarkdown(f *testing.F) {
	for _, seed := range []string{
		"Text\n\n  code\n\nMore text.",
		"- root\n  - child\n\n  command --flag",
		"```go\nfmt.Println(\"```\")\n```",
		"~~~yaml\nkey: value\n~~~\n\n> quote",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		got := formatDescriptionMarkdown(input, 80, "*")
		assertMarkdownParses(t, got)
	})
}

// TestNormalizeMarkdownSpacingAddsBlankAfterFence separates closing fences from subsequent text.
func TestNormalizeMarkdownSpacingAddsBlankAfterFence(t *testing.T) {
	t.Parallel()

	got := normalizeMarkdownSpacing(`~~~yaml
key: value
~~~
<!-- marker -->`)
	want := `~~~yaml
key: value
~~~

<!-- marker -->`

	if got != want {
		t.Fatalf("normalizeMarkdownSpacing() = %q, want %q", got, want)
	}
}

// TestTrimTrailingWhitespace checks line endings and trailing spaces.
func TestTrimTrailingWhitespace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty",
			in:   "",
			want: "",
		},
		{
			name: "unchanged",
			in:   "one\ntwo",
			want: "one\ntwo",
		},
		{
			name: "each line",
			in:   "one \t\ntwo\t\nthree ",
			want: "one\ntwo\nthree",
		},
		{
			name: "blank line",
			in:   "one\n \t\ntwo",
			want: "one\n\ntwo",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := trimTrailingWhitespace(test.in); got != test.want {
				t.Fatalf("trimTrailingWhitespace() = %q, want %q", got, test.want)
			}
		})
	}
}

// assertMarkdownParses checks the formatted text with the Markdown parser.
func assertMarkdownParses(t *testing.T, input string) {
	t.Helper()

	source := []byte(input)
	document := goldmark.DefaultParser().Parse(text.NewReader(source))

	if document == nil {
		t.Fatal("Markdown parser returned nil document")
	}

	var rendered bytes.Buffer

	if err := goldmark.Convert(source, &rendered); err != nil {
		t.Fatalf("render Markdown: %v", err)
	}
}
