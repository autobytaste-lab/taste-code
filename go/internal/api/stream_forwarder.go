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
	if f.accumulated == "" {
		f.accumulated = text
		return text
	}
	if strings.HasPrefix(text, f.accumulated) && len(text) > len(f.accumulated) {
		delta := strings.TrimPrefix(text, f.accumulated)
		f.accumulated = text
		return delta
	}
	f.accumulated += text
	return text
}
