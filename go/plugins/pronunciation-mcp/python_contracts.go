// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

// sanitizePythonAssessment strips a raw Python API response to allowed keys
// and fills default values for missing ones. Returns (sanitized, ok).
func sanitizePythonAssessment(raw map[string]any) (map[string]any, bool) {
	if raw == nil {
		return nil, false
	}
	if _, ok := raw["recognized_text"].(string); !ok {
		return nil, false
	}
	if _, ok := raw["score"]; !ok {
		if _, ok := raw["score_percent"]; !ok {
			return nil, false
		}
	}
	allowed := map[string]bool{
		"score": true, "score_percent": true, "band": true, "highlight_color": true, "praise": true, "praise_options": true,
		"expected_text": true, "recognized_text": true, "language": true, "incorrect": true, "missing_words": true, "unexpected_words": true,
		"word_highlights": true, "phoneme_details": true, "ida_analysis": true, "ida_details": true, "requirements_source": true,
		"scores": true, "feedback": true, "pronunciation_breakdown": true, "words": true,
	}
	assessment := map[string]any{}
	for key, value := range raw {
		if allowed[key] {
			assessment[key] = value
		}
	}
	if _, ok := assessment["score"]; !ok {
		assessment["score"] = assessment["score_percent"]
	}
	if _, ok := assessment["recommendations"]; !ok {
		assessment["recommendations"] = []string{"Review the word-level and sound-level pronunciation feedback, then record the target phrase again."}
	}
	assessment["model_only_assessment"] = false
	return assessment, true
}
