package plugintool

import "regexp"

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(token\s*[=:]\s*)"[^"]+"`),
	regexp.MustCompile(`(?i)(token\s*[=:]\s*)'[^']+'`),
	regexp.MustCompile(`(?i)(token\s*[=:]\s*)[^\s,;]+`),
	regexp.MustCompile(`(?i)(api[_-]?key\s*[=:]\s*)[^\s,;]+`),
	regexp.MustCompile(`(?i)(password\s*[=:]\s*)[^\s,;]+`),
	regexp.MustCompile(`(?i)(secret\s*[=:]\s*)[^\s,;]+`),
}

func RedactSecrets(text string) string {
	out := text
	for _, pattern := range secretPatterns {
		out = pattern.ReplaceAllString(out, `${1}[REDACTED]`)
	}
	return out
}
