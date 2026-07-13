// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import "strings"

// streamDeltaForwarder converts cumulative snapshots into true token deltas
// for a single streaming field (text or reasoning).
//
// Most OpenAI-compatible providers emit incremental deltas (each chunk only
// carries the freshly decoded tokens), but some adapters surface the full text
// so far on every chunk. Flutter appends every delta it receives verbatim, so
// forwarding a cumulative snapshot duplicates assistant text or reasoning.
//
// The rule is unambiguous: a genuine delta can never be a strict superset of
// everything emitted so far, while a cumulative snapshot always is. If the
// incoming text starts with the entire accumulated output and adds more, strip
// the prefix; otherwise forward it verbatim. This cannot "lock" into a wrong
// mode the way a per-chunk delta/cumulative classifier can.
type streamDeltaForwarder struct {
	accumulated string
}

func (f *streamDeltaForwarder) delta(text string) string {
	if text == "" {
		return ""
	}
	text = collapseAdjacentRepeatedAssistantText(text)
	if f.accumulated == "" {
		f.accumulated = text
		return text
	}
	if strings.HasPrefix(text, f.accumulated) && len(text) > len(f.accumulated) {
		delta := strings.TrimPrefix(text, f.accumulated)
		f.accumulated = text
		return delta
	}
	if assistantRepeatedTextKey(text) != "" &&
		strings.HasSuffix(assistantRepeatedTextKey(f.accumulated), assistantRepeatedTextKey(text)) {
		return ""
	}
	f.accumulated += text
	return text
}

func collapseAdjacentRepeatedAssistantText(text string) string {
	for {
		collapsed, changed := collapseWholeAdjacentRepeatedAssistantText(text)
		if !changed {
			return text
		}
		text = collapsed
	}
}

func collapseWholeAdjacentRepeatedAssistantText(text string) (string, bool) {
	core := strings.TrimSpace(text)
	if assistantRepeatedTextKey(core) == "" {
		return text, false
	}
	leadingLen := len(text) - len(strings.TrimLeft(text, " \t\r\n"))
	trailingLen := len(text) - len(strings.TrimRight(text, " \t\r\n"))
	leading := text[:leadingLen]
	trailing := ""
	if trailingLen > 0 {
		trailing = text[len(text)-trailingLen:]
	}
	for i := 1; i < len(core); i++ {
		if !assistantRepeatedTextSplitBoundary(core, i) {
			continue
		}
		left := strings.TrimSpace(core[:i])
		right := strings.TrimSpace(core[i:])
		key := assistantRepeatedTextKey(left)
		if key != "" && key == assistantRepeatedTextKey(right) {
			return leading + left + trailing, true
		}
	}
	return text, false
}

func assistantRepeatedTextSplitBoundary(text string, i int) bool {
	if i <= 0 || i >= len(text) {
		return false
	}
	prev := text[i-1]
	next := text[i]
	return prev == ' ' || prev == '\t' || prev == '\n' || prev == '\r' ||
		prev == '.' || prev == '!' || prev == '?' || prev == ':' ||
		next == ' ' || next == '\t' || next == '\n' || next == '\r'
}

func assistantRepeatedTextKey(text string) string {
	compact := strings.ToLower(strings.Join(strings.Fields(text), " "))
	if len(compact) < 24 {
		return ""
	}
	return compact
}
