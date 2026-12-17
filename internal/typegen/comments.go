// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 WoozyMasta
// Source: https://github.com/woozymasta/schemadoc

package typegen

import (
	"go/doc/comment"
	"regexp"
	"strings"
)

// commentReferencePattern matches unresolved Go symbol references, not prose.
var commentReferencePattern = regexp.MustCompile(
	`\[((?:[\pL\pN_][\pL\pN_./-]*/)?[\pL_][\pL\pN_]*(?:\.[\pL_][\pL\pN_]*)*)\]`,
)

// normalizeGoDocComment renders semantic blocks with one LF between them.
func normalizeGoDocComment(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	var parser comment.Parser

	doc := parser.Parse(text)
	blocks := make([]string, 0, len(doc.Content))

	for _, block := range doc.Content {
		blocks = append(blocks, renderCommentBlock(block))
	}

	return strings.Join(blocks, "\n")
}

// renderCommentBlock preserves list and code structure without Markdown headings.
func renderCommentBlock(block comment.Block) string {
	switch block := block.(type) {
	case *comment.Paragraph:
		return renderCommentText(block.Text)

	case *comment.Heading:
		text := renderCommentText(block.Text)
		if text != "" && !strings.ContainsAny(text[len(text)-1:], ":.?!;") {
			text += ":"
		}

		return text

	case *comment.Code:
		return indentCommentLines(strings.TrimSuffix(block.Text, "\n"), "    ")

	case *comment.List:
		items := make([]string, 0, len(block.Items))
		for _, item := range block.Items {
			marker := "- "
			if item.Number != "" {
				marker = item.Number + ". "
			}

			var text strings.Builder

			for index, content := range item.Content {
				rendered := renderCommentBlock(content)

				if _, paragraph := content.(*comment.Paragraph); index == 0 && paragraph {
					text.WriteString(marker)
					text.WriteString(rendered)

					continue
				}

				if index == 0 {
					text.WriteString(strings.TrimSpace(marker))
				}

				text.WriteByte('\n')
				text.WriteString(indentCommentLines(rendered, "  "))
			}

			items = append(items, text.String())
		}

		return strings.Join(items, "\n")

	default:
		return ""
	}
}

// renderCommentText expands URL references and strips Go doc link syntax.
func renderCommentText(parts []comment.Text) string {
	var out strings.Builder

	for _, part := range parts {
		switch part := part.(type) {
		case comment.Plain:
			out.WriteString(commentReferencePattern.ReplaceAllString(string(part), "$1"))

		case comment.Italic:
			out.WriteString(string(part))

		case *comment.DocLink:
			out.WriteString(renderCommentText(part.Text))

		case *comment.Link:
			label := renderCommentText(part.Text)
			out.WriteString(label)

			if label != part.URL {
				out.WriteString(" (")
				out.WriteString(part.URL)
				out.WriteByte(')')
			}
		}
	}

	return strings.Join(strings.Fields(out.String()), " ")
}

// indentCommentLines retains every code or continuation line, including blanks.
func indentCommentLines(text, indent string) string {
	return indent + strings.ReplaceAll(text, "\n", "\n"+indent)
}
