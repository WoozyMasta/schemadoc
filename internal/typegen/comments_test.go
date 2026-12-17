// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"go/doc/comment"
	"testing"
)

// TestFullTypeNameSanitizer checks stable import path normalization.
func TestFullTypeNameSanitizer(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"GitHub.COM/acme/common": "github_com_acme_common",
		"example.com/a-b/pkg_v2": "example_com_a_b_pkg_v2",
		"例/δοκιμή/common":        "common",
		"///":                    "",
	}

	for input, want := range cases {
		if got := sanitizeFullTypeNamePart(input); got != want {
			t.Fatalf("sanitizeFullTypeNamePart(%q)=%q, want %q", input, got, want)
		}
	}

	if got := sanitizeTypeNamePart("Модель"); got != "модель" {
		t.Fatalf("package-mode sanitizer changed: %q", got)
	}
}

// TestNormalizeGoDocComment covers prose, links, lists and code blocks.
func TestNormalizeGoDocComment(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty",
			input: "",
			want:  "",
		},
		{
			name:  "line endings",
			input: "First\r\nwrapped.\r\n\r\nSecond.\rThird.",
			want:  "First wrapped.\nSecond. Third.",
		},
		{
			name:  "spaces",
			input: "One  two\tthree.\nNext line.",
			want:  "One two three. Next line.",
		},
		{
			name:  "named link",
			input: "Read [the guide].\n\n[the guide]: https://example.com/guide",
			want:  "Read the guide (https://example.com/guide).",
		},
		{
			name:  "automatic URL",
			input: "Visit https://example.com/guide now.",
			want:  "Visit https://example.com/guide now.",
		},
		{
			name:  "symbol references",
			input: "Use [SomeType], [SomeType.Method], [pkg.Func], [path/pkg.Type].",
			want:  "Use SomeType, SomeType.Method, pkg.Func, path/pkg.Type.",
		},
		{
			name:  "literal prose",
			input: "Keep [read this section], [123], `code`, and **bold**.",
			want:  "Keep [read this section], [123], `code`, and **bold**.",
		},
		{
			name: "heading",
			input: `Intro.

# Allowed usage patterns

Text.`,
			want: "Intro.\nAllowed usage patterns:\nText.",
		},
		{
			name:  "punctuated heading",
			input: "# Already done!",
			want:  "Already done!",
		},
		{
			name: "unordered list",
			input: `Values:

  - First item
    wrapped.
  - Second item.
`,
			want: "Values:\n- First item wrapped.\n- Second item.",
		},
		{
			name: "ordered list",
			input: `Steps:

  3. First.
  4. Second.`,
			want: "Steps:\n3. First.\n4. Second.",
		},
		{
			name:  "code",
			input: "Example:\n\n\tfirst()\n\n\t  second()\n",
			want:  "Example:\n    first()\n    \n      second()",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := normalizeGoDocComment(test.input); got != test.want {
				t.Fatalf("normalizeGoDocComment() = %q, want %q", got, test.want)
			}
		})
	}
}

// TestRenderCommentBlocks checks indentation in nested lists.
func TestRenderCommentBlocks(t *testing.T) {
	t.Parallel()

	block := &comment.List{
		Items: []*comment.ListItem{
			{
				Number: "7",
				Content: []comment.Block{
					&comment.Paragraph{Text: []comment.Text{comment.Plain("First paragraph.")}},
					&comment.Paragraph{Text: []comment.Text{comment.Plain("Second paragraph.")}},
					&comment.Code{Text: "first()\nsecond()\n"},
				},
			},
		},
	}
	want := `7. First paragraph.
  Second paragraph.
      first()
      second()`

	if got := renderCommentBlock(block); got != want {
		t.Fatalf("renderCommentBlock() = %q, want %q", got, want)
	}

	parts := []comment.Text{
		&comment.DocLink{
			Text: []comment.Text{comment.Plain("SomeType.Method")},
		},
	}

	if got := renderCommentText(parts); got != "SomeType.Method" {
		t.Fatalf("renderCommentText() = %q", got)
	}
}
