// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ExtractText / LooksLikePDFPath extracts readable text from PDF files by parsing stream objects (FlateDecode/inflate decompression) and extracting ASCII text between BT/ET markers.
package tools

import (
	"bufio"
	"bytes"
	"compress/flate"
	"fmt"
	"os"
	"strings"
)

// ExtractText extracts all readable text from a PDF file.
func ExtractText(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read PDF: %w", err)
	}
	return extractTextFromBytes(data), nil
}

// LooksLikePDFPath checks if a user-supplied path looks like a PDF file reference.
func LooksLikePDFPath(text string) (string, bool) {
	for _, token := range strings.Fields(text) {
		cleaned := strings.Trim(token, "'\"`")
		if dotPos := strings.LastIndex(cleaned, "."); dotPos > 0 && len(cleaned)-dotPos == 4 {
			ext := cleaned[dotPos+1:]
			if strings.EqualFold(ext, "pdf") {
				return cleaned, true
			}
		}
	}
	return "", false
}

// MaybeExtractPDFFromPrompt auto-extracts text from a PDF path mentioned in a user prompt.
func MaybeExtractPDFFromPrompt(prompt string) (string, string, bool) {
	pdfPath, ok := LooksLikePDFPath(prompt)
	if !ok {
		return "", "", false
	}

	info, err := os.Stat(pdfPath)
	if err != nil || info.IsDir() {
		return "", "", false
	}

	text, err := ExtractText(pdfPath)
	if err != nil || text == "" {
		return "", "", false
	}
	return pdfPath, text, true
}

// extractTextFromBytes extracts all readable text from raw PDF bytes.
func extractTextFromBytes(data []byte) string {
	var allText strings.Builder
	offset := 0

	for offset < len(data) {
		streamStart := findSubsequence(data[offset:], []byte("stream"))
		if streamStart == -1 {
			break
		}
		absStart := offset + streamStart

		contentStart := skipStreamEOL(data, absStart+len("stream"))

		endRel := findSubsequence(data[contentStart:], []byte("endstream"))
		if endRel == -1 {
			break
		}
		streamEnd := contentStart + endRel

		// Look backwards from "stream" for a FlateDecode hint.
		dictWindowStart := absStart
		if dictWindowStart > 512 {
			dictWindowStart -= 512
		}
		dictWindow := data[dictWindowStart:absStart]
		isFlate := findSubsequence(dictWindow, []byte("FlateDecode")) != -1

		raw := data[contentStart:streamEnd]
		var streamBytes []byte
		if isFlate {
			decompressed, err := inflate(raw)
			if err != nil {
				offset = streamEnd
				continue
			}
			streamBytes = decompressed
		} else {
			streamBytes = raw
		}

		text := extractBTETText(streamBytes)
		if text != "" {
			if allText.Len() > 0 {
				allText.WriteByte('\n')
			}
			allText.WriteString(text)
		}

		offset = streamEnd
	}

	return allText.String()
}

// extractBTETText extracts text from PDF content-stream operators between BT and ET markers.
func extractBTETText(stream []byte) string {
	text := string(stream)
	var result strings.Builder
	inBT := false

	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		trimmed := strings.TrimSpace(scanner.Text())
		if trimmed == "BT" {
			inBT = true
			continue
		}
		if trimmed == "ET" {
			inBT = false
			continue
		}
		if !inBT {
			continue
		}

		// Tj operator: (text) Tj
		if strings.HasSuffix(trimmed, "Tj") && len(trimmed) > 2 {
			if s := extractParenthesizedString(trimmed); s != "" {
				if result.Len() > 0 && !strings.HasSuffix(result.String(), "\n") {
					result.WriteByte(' ')
				}
				result.WriteString(s)
			}
		} else if strings.HasSuffix(trimmed, "TJ") && len(trimmed) > 2 {
			extracted := extractTJArray(trimmed)
			if extracted != "" {
				if result.Len() > 0 && !strings.HasSuffix(result.String(), "\n") {
					result.WriteByte(' ')
				}
				result.WriteString(extracted)
			}
		} else if isNewlineShowOperator(trimmed) {
			if s := extractParenthesizedString(trimmed); s != "" {
				if result.Len() > 0 {
					result.WriteByte('\n')
				}
				result.WriteString(s)
			}
		}
	}

	return result.String()
}

// isNewlineShowOperator returns true when trimmed looks like a ' or " text-show operator.
func isNewlineShowOperator(trimmed string) bool {
	if len(trimmed) > 1 && trimmed[len(trimmed)-1] == '\'' {
		return true
	}
	if strings.Contains(trimmed, "(") && len(trimmed) > 0 && trimmed[len(trimmed)-1] == '"' {
		return true
	}
	return false
}

// extractParenthesizedString pulls the text from the first (...) group.
func extractParenthesizedString(input string) string {
	open := strings.IndexByte(input, '(')
	if open < 0 {
		return ""
	}
	b := []byte(input)
	var depth int
	var result strings.Builder
	i := open

	for i < len(b) {
		switch b[i] {
		case '(':
			if depth > 0 {
				result.WriteByte('(')
			}
			depth++
		case ')':
			depth--
			if depth == 0 {
				return result.String()
			}
			result.WriteByte(')')
		case '\\':
			i++
			if i >= len(b) {
				break
			}
			switch b[i] {
			case 'n':
				result.WriteByte('\n')
			case 'r':
				result.WriteByte('\r')
			case 't':
				result.WriteByte('\t')
			case '\\':
				result.WriteByte('\\')
			case '(':
				result.WriteByte('(')
			case ')':
				result.WriteByte(')')
			default:
				// Octal sequences — up to 3 digits.
				if b[i] >= '0' && b[i] <= '7' {
					octal := int(b[i] - '0')
					for j := 0; j < 2; j++ {
						if i+1 < len(b) && b[i+1] >= '0' && b[i+1] <= '7' {
							i++
							octal = octal*8 + int(b[i]-'0')
						} else {
							break
						}
					}
					if char := rune(octal); char > 0 {
						result.WriteRune(char)
					}
				} else {
					result.WriteByte(b[i])
				}
			}
		default:
			result.WriteByte(b[i])
		}
		i++
	}

	return "" // unbalanced
}

// extractTJArray extracts concatenated strings from a TJ array.
func extractTJArray(input string) string {
	var result strings.Builder
	bracketStart := strings.IndexByte(input, '[')
	if bracketStart < 0 {
		return ""
	}
	bracketEnd := strings.LastIndexByte(input, ']')
	if bracketEnd <= bracketStart {
		return ""
	}
	inner := input[bracketStart+1 : bracketEnd]

	i := 0
	b := []byte(inner)
	for i < len(b) {
		if b[i] == '(' {
			s := extractParenthesizedString(inner[i:])
			if s != "" {
				result.WriteString(s)
				// Skip past the closing paren.
				var depth int
				for j := i; j < len(b); j++ {
					i = j + 1
					if b[j] == '(' {
						depth++
					} else if b[j] == ')' {
						depth--
						if depth == 0 {
							break
						}
					}
				}
			}
		} else {
			i++
		}
	}

	return result.String()
}

// skipStreamEOL skips past the end-of-line marker after "stream".
func skipStreamEOL(data []byte, pos int) int {
	if pos < len(data) && data[pos] == '\r' {
		if pos+1 < len(data) && data[pos+1] == '\n' {
			return pos + 2
		}
		return pos + 1
	}
	if pos < len(data) && data[pos] == '\n' {
		return pos + 1
	}
	return pos
}

// findSubsequence finds the first occurrence of needle in haystack.
func findSubsequence(haystack, needle []byte) int {
	for i := 0; i <= len(haystack)-len(needle); i++ {
		if bytes.Equal(haystack[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

// inflate decompresses zlib/deflate data using Go's standard library.
func inflate(data []byte) ([]byte, error) {
	r := bytes.NewReader(data)
	d := flate.NewReader(r)
	defer d.Close()

	var buf strings.Builder
	buf.Grow(len(data)) // optimistic sizing
	for {
		b := make([]byte, 4096)
		n, readErr := d.Read(b)
		if n > 0 {
			buf.Write(b[:n])
		}
		if readErr != nil {
			break
		}
	}
	return []byte(buf.String()), nil
}
