// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

var (
	appStyle                      = lipgloss.NewStyle().Foreground(lipgloss.Color("#F1F3F5"))
	titleStyle                    = lipgloss.NewStyle().Foreground(lipgloss.Color("#F1F3F5"))
	mutedStyle                    = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8"))
	accentStyle                   = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	robotBodyPixelStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	robotDarkPixelStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#050505"))
	promptBandStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#F6F6F6"))
	responseStyle                 = lipgloss.NewStyle().Foreground(lipgloss.Color("#F3F4F8"))
	streamBulletStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	doneBulletStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8"))
	errorStyle                    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83"))
	ruleStyle                     = lipgloss.NewStyle().Foreground(lipgloss.Color("#9B9B9B"))
	inputStyle                    = lipgloss.NewStyle().Foreground(lipgloss.Color("#F4F5F8"))
	slashSuggestionHelpStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	slashSuggestionStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#C9CDD6"))
	slashSuggestionSelectedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	queueHeaderStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	queueItemStyle                = lipgloss.NewStyle().Foreground(lipgloss.Color("#D8DEE9"))
	statusArrowStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	sessionFooterStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	providerStatusStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	providerDoneStatusStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B"))
	AutoByTastetatusStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	contextOKStyle                = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B"))
	contextWarnStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	contextDangerStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83"))
	guideLabelStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	guideCommandStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	markdownHeadingStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Bold(true)
	markdownBulletStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	markdownNumberedStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5E8B0"))
	markdownTaskPendingStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	markdownTaskDoneStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B"))
	markdownQuoteStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8")).Italic(true)
	markdownCodeStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#A7F3D0"))
	markdownCodeHeaderStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	markdownCodeKeywordStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Bold(true)
	markdownCodeStringStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5E8B0"))
	markdownCodeCommentStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EA1A8")).Italic(true)
	markdownCodeNumberStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	toolStyle                     = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolHeaderStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneHeaderStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneDetailStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneBodyStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneMetaStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolErrorHeaderStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83"))
	toolHeaderDetailStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolSectionHeaderStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolParallelStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolParallelDoneStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	todoSummaryLineStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#C7D2FE"))
	todoPendingLineStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	todoActiveLineStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	todoDoneLineStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#70D47B"))
	todoMetaLineStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	todoTipLineStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#E3C75F"))
	workforceStatusStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#BAE6FD"))
	workforceHeaderStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC"))
	workforceAgentStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#C9CDD6"))
	taskToolHeaderStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	taskToolHeaderAltStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	taskToolStyle                 = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	taskToolAltStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	diffAddStyle                  = lipgloss.NewStyle().Foreground(lipgloss.Color("#B9FBC0")).Background(lipgloss.Color("#123D24"))
	diffRemoveStyle               = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD6D6")).Background(lipgloss.Color("#4A1518"))
	diffAddBgColor                = lipgloss.Color("#123D24")
	diffRemoveBgColor             = lipgloss.Color("#4A1518")
	diffMetaStyle                 = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	diffContextStyle              = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashPromptLineStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashMetaLineStyle             = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashSuccessLineStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashErrorLineStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B83"))
	bashOutputLineStyle           = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashMutedLineStyle            = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	compactDiffMetaStyle          = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	compactDiffContextStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	changedFileSummaryHeaderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#F0D166"))
	changedFileSummaryLineStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#F5E8B0"))
	changedFileSummaryAddStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#00A847"))
	changedFileSummaryRemoveStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#D01B1B"))
)

// applyBubbleREPLTheme updates the package-level styles used by the compact
// Bubble REPL renderer. The renderer is intentionally style-global because many
// small helper functions compose output without carrying model state; refresh
// these styles when the TUI model is created so configured light themes do not
// render near-white text on light terminals.
func applyBubbleREPLTheme(name string) {
	theme := ForTheme(resolveBubbleREPLThemeName(name))
	primary := lipglossColor(theme.TextPrimary)
	secondary := lipglossColor(theme.TextSecondary)
	accent := lipglossColor(theme.Strong)
	info := lipglossColor(theme.Info)
	success := lipglossColor(theme.Success)
	warning := lipglossColor(theme.Warning)
	errorColor := lipglossColor(theme.Error)
	border := lipglossColor(theme.Border)
	heading := lipglossColor(theme.Heading)
	emphasis := lipglossColor(theme.Emphasis)
	inlineCode := lipglossColor(theme.InlineCode)
	quote := lipglossColor(theme.Quote)

	appStyle = lipgloss.NewStyle().Foreground(primary)
	titleStyle = lipgloss.NewStyle().Foreground(primary)
	mutedStyle = lipgloss.NewStyle().Foreground(secondary)
	accentStyle = lipgloss.NewStyle().Foreground(accent)
	robotBodyPixelStyle = lipgloss.NewStyle().Foreground(accent)
	robotDarkPixelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#050505"))
	promptBandStyle = lipgloss.NewStyle().Foreground(primary)
	responseStyle = lipgloss.NewStyle().Foreground(primary)
	streamBulletStyle = lipgloss.NewStyle().Foreground(info)
	doneBulletStyle = lipgloss.NewStyle().Foreground(secondary)
	errorStyle = lipgloss.NewStyle().Foreground(errorColor)
	ruleStyle = lipgloss.NewStyle().Foreground(border)
	inputStyle = lipgloss.NewStyle().Foreground(primary)
	slashSuggestionHelpStyle = lipgloss.NewStyle().Foreground(info)
	slashSuggestionStyle = lipgloss.NewStyle().Foreground(primary)
	slashSuggestionSelectedStyle = lipgloss.NewStyle().Foreground(accent)
	queueHeaderStyle = lipgloss.NewStyle().Foreground(accent)
	queueItemStyle = lipgloss.NewStyle().Foreground(primary)
	statusArrowStyle = lipgloss.NewStyle().Foreground(accent)
	sessionFooterStyle = lipgloss.NewStyle().Foreground(emphasis)
	providerStatusStyle = lipgloss.NewStyle().Foreground(info)
	providerDoneStatusStyle = lipgloss.NewStyle().Foreground(success)
	AutoByTastetatusStyle = lipgloss.NewStyle().Foreground(emphasis)
	contextOKStyle = lipgloss.NewStyle().Foreground(success)
	contextWarnStyle = lipgloss.NewStyle().Foreground(warning)
	contextDangerStyle = lipgloss.NewStyle().Foreground(errorColor)
	guideLabelStyle = lipgloss.NewStyle().Foreground(info)
	guideCommandStyle = lipgloss.NewStyle().Foreground(accent)
	markdownHeadingStyle = lipgloss.NewStyle().Foreground(heading).Bold(true)
	markdownBulletStyle = lipgloss.NewStyle().Foreground(emphasis)
	markdownNumberedStyle = lipgloss.NewStyle().Foreground(accent)
	markdownTaskPendingStyle = lipgloss.NewStyle().Foreground(warning)
	markdownTaskDoneStyle = lipgloss.NewStyle().Foreground(success)
	markdownQuoteStyle = lipgloss.NewStyle().Foreground(quote).Italic(true)
	markdownCodeStyle = lipgloss.NewStyle().Foreground(inlineCode)
	markdownCodeHeaderStyle = lipgloss.NewStyle().Foreground(accent)
	markdownCodeKeywordStyle = lipgloss.NewStyle().Foreground(info).Bold(true)
	markdownCodeStringStyle = lipgloss.NewStyle().Foreground(accent)
	markdownCodeCommentStyle = lipgloss.NewStyle().Foreground(secondary).Italic(true)
	markdownCodeNumberStyle = lipgloss.NewStyle().Foreground(emphasis)
	toolStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolHeaderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneHeaderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneDetailStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneBodyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolDoneMetaStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolErrorHeaderStyle = lipgloss.NewStyle().Foreground(errorColor)
	toolHeaderDetailStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolSectionHeaderStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolParallelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	toolParallelDoneStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	todoSummaryLineStyle = lipgloss.NewStyle().Foreground(emphasis)
	todoPendingLineStyle = lipgloss.NewStyle().Foreground(warning)
	todoActiveLineStyle = lipgloss.NewStyle().Foreground(info)
	todoDoneLineStyle = lipgloss.NewStyle().Foreground(success)
	todoMetaLineStyle = lipgloss.NewStyle().Foreground(secondary)
	todoTipLineStyle = lipgloss.NewStyle().Foreground(accent)
	workforceStatusStyle = lipgloss.NewStyle().Foreground(info)
	workforceHeaderStyle = lipgloss.NewStyle().Foreground(info)
	workforceAgentStyle = lipgloss.NewStyle().Foreground(primary)
	taskToolHeaderStyle = lipgloss.NewStyle().Foreground(secondary)
	taskToolHeaderAltStyle = lipgloss.NewStyle().Foreground(secondary)
	taskToolStyle = lipgloss.NewStyle().Foreground(secondary)
	taskToolAltStyle = lipgloss.NewStyle().Foreground(secondary)
	diffAddStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#B9FBC0")).Background(lipgloss.Color("#123D24"))
	diffRemoveStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD6D6")).Background(lipgloss.Color("#4A1518"))
	diffAddBgColor = lipgloss.Color("#123D24")
	diffRemoveBgColor = lipgloss.Color("#4A1518")
	diffMetaStyle = lipgloss.NewStyle().Foreground(secondary)
	diffContextStyle = lipgloss.NewStyle().Foreground(secondary)
	bashPromptLineStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashMetaLineStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashSuccessLineStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashErrorLineStyle = lipgloss.NewStyle().Foreground(errorColor)
	bashOutputLineStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	bashMutedLineStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	compactDiffMetaStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	compactDiffContextStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8D929C"))
	changedFileSummaryHeaderStyle = lipgloss.NewStyle().Foreground(accent)
	changedFileSummaryLineStyle = lipgloss.NewStyle().Foreground(primary)
	changedFileSummaryAddStyle = lipgloss.NewStyle().Foreground(success)
	changedFileSummaryRemoveStyle = lipgloss.NewStyle().Foreground(errorColor)
}

// resolveBubbleREPLThemeName implements the resolve bubble repl theme name operation.
func resolveBubbleREPLThemeName(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto":
		return DefaultThemeName
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

// lipglossColor implements the lipgloss color operation.
func lipglossColor(color RgbColor) lipgloss.Color {
	return lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", color.R, color.G, color.B))
}

// renderUserBlock implements the render user block operation.
func renderUserBlock(entry bubbleEntry, contentWidth int, bandWidth int) []string {
	content := strings.TrimRight(entry.Content, "\n")
	if looksLikeMarkdownContent(content) {
		content = markdownDisplayContent(content)
	}
	wrapped := wrapText(content, max(1, contentWidth))
	if len(wrapped) == 0 {
		return nil
	}
	lines := make([]string, 0, len(wrapped)+1)
	for i, line := range wrapped {
		prefix := "  "
		if i == 0 {
			prefix = "› "
		}
		lines = append(lines, promptBandStyle.Width(max(1, bandWidth)).Render(prefix+line))
	}
	lines = append(lines, "")
	return lines
}

// renderAssistantBlock implements the render assistant block operation.
func renderAssistantBlock(entry bubbleEntry, width int) []string {
	return renderAssistantBlockWithFrame(entry, width, 0)
}

// renderAssistantBlockWithFrame implements the render assistant block with frame operation.
func renderAssistantBlockWithFrame(entry bubbleEntry, width int, frame int) []string {
	content := normalizeAssistantDisplayContent(entry.Content)
	if content == "" {
		if entry.Streaming && entry.Finish == "" {
			// Empty streaming assistant entries are placeholders used to keep turn
			// state while the model has not produced content yet. The live status line
			// rendered by activeMainContentStatus is the single visible "Thinking"
			// indicator; rendering one here too duplicates "* Thinking" in the TUI.
			return nil
		}
		return nil
	}
	if looksLikeCodeReviewDiff(content) {
		entry.Content = content
		return renderCodeReviewDiffBlockWithFrame(entry, width, frame)
	}
	markdownFormatted := looksLikeMarkdownContent(content)
	if markdownFormatted {
		content = markdownDisplayContent(content)
	}
	rawContent := entry.Content
	entry.Content = content
	var lines []string
	contentWidth := max(1, width-2)
	wrapped := wrapAssistantDisplaySegments(entry, rawContent, content, contentWidth, frame, markdownFormatted)
	for i, line := range wrapped {
		if i == 0 {
			lines = append(lines, assistantBullet(entry, frame)+" "+line)
			continue
		}
		lines = append(lines, renderAssistantDisplayLineWithPrefix("  ", line))
	}
	lines = append(lines, "")
	lines = append(lines, renderTurnPreviewImages(entry.PreviewImages, width)...)
	lines = append(lines, "")
	return lines
}

// renderAssistantTextLine implements the render assistant text line operation.
func renderAssistantTextLine(line string) string {
	return renderAssistantTextLineWithMarkdown(line, true)
}

// renderAssistantTextLineWithMarkdown implements the render assistant text line with markdown
// operation.
func renderAssistantTextLineWithMarkdown(line string, markdownFormatted bool) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return responseStyle.Render(line)
	}
	if markdownFormatted {
		if styled, ok := renderMarkdownDisplayStyledLine(line); ok {
			return styled
		}
	}
	if isGuideLabelLine(trimmed) {
		return guideLabelStyle.Render(line)
	}
	if containsSlashCommand(trimmed) {
		return guideCommandStyle.Render(line)
	}
	return responseStyle.Render(line)
}

// wrapAssistantDisplaySegments implements the wrap assistant display segments operation.
func wrapAssistantDisplaySegments(entry bubbleEntry, rawContent string, content string, width int, frame int, markdownFormatted bool) []string {
	if width <= 0 {
		width = 80
	}
	freshStart, freshEnd := assistantRevealRangeForDisplay(entry, rawContent, content)
	freshAge := frame - entry.RevealFrame
	animateFresh := entry.Streaming && entry.Finish == "" && freshEnd > freshStart && freshAge >= 0 && freshAge < assistantRevealAnimationFrames()

	var out []string
	position := 0
	for _, paragraph := range strings.Split(content, "\n") {
		paragraphRunes := []rune(paragraph)
		if len(paragraphRunes) == 0 {
			out = append(out, "")
			position++
			continue
		}
		for len(paragraphRunes) > width {
			cut := width
			for i := width; i > 0; i-- {
				if paragraphRunes[i-1] == ' ' || paragraphRunes[i-1] == '\t' {
					cut = i
					break
				}
			}
			out = append(out, renderAssistantDisplayRunes(paragraphRunes[:cut], position, freshStart, freshEnd, animateFresh, freshAge, markdownFormatted))
			position += cut
			paragraphRunes = []rune(strings.TrimLeft(string(paragraphRunes[cut:]), " \t"))
		}
		out = append(out, renderAssistantDisplayRunes(paragraphRunes, position, freshStart, freshEnd, animateFresh, freshAge, markdownFormatted))
		position += len(paragraphRunes) + 1
	}
	return out
}

// assistantRevealRangeForDisplay translates reveal indexes recorded against the raw streamed
// assistant buffer into indexes for the normalized display buffer. Markdown rendering can remove
// markers (for example "- " -> "• ") or fence lines, and if we keep raw indexes the fresh range
// may land past the displayed text. That makes live markdown answers appear to stop revealing
// intermittently even though the full content is present in history.
func assistantRevealRangeForDisplay(entry bubbleEntry, rawContent string, displayContent string) (int, int) {
	rawContent = normalizeAssistantDisplayContent(rawContent)
	displayContent = normalizeAssistantDisplayContent(displayContent)
	if rawContent == displayContent {
		return clampRevealRange(entry.RevealStart, entry.RevealEnd, utf8.RuneCountInString(displayContent))
	}
	rawRunes := []rune(rawContent)
	if len(rawRunes) == 0 {
		return 0, 0
	}
	start := min(max(0, entry.RevealStart), len(rawRunes))
	end := min(max(start, entry.RevealEnd), len(rawRunes))
	prefixDisplay := markdownDisplayContent(string(rawRunes[:start]))
	freshDisplay := markdownDisplayContent(string(rawRunes[start:end]))
	freshStart := utf8.RuneCountInString(prefixDisplay)
	freshEnd := freshStart + utf8.RuneCountInString(freshDisplay)
	return clampRevealRange(freshStart, freshEnd, utf8.RuneCountInString(displayContent))
}

func clampRevealRange(start, end, limit int) (int, int) {
	if limit < 0 {
		limit = 0
	}
	start = min(max(0, start), limit)
	end = min(max(start, end), limit)
	return start, end
}

// renderAssistantDisplayRunes implements the render assistant display runes operation.
func renderAssistantDisplayRunes(runes []rune, lineStart int, freshStart int, freshEnd int, animateFresh bool, freshAge int, markdownFormatted bool) string {
	if len(runes) == 0 {
		return ""
	}
	line := string(runes)
	if !animateFresh || freshEnd <= lineStart || freshStart >= lineStart+len(runes) {
		return renderAssistantTextLineWithMarkdown(line, markdownFormatted)
	}
	trimmed := strings.TrimSpace(line)
	baseStyle := responseStyle
	if markdownFormatted {
		if styled, ok := markdownDisplayBaseStyle(line); ok {
			baseStyle = styled
		}
	}
	if isGuideLabelLine(trimmed) {
		baseStyle = guideLabelStyle
	} else if containsSlashCommand(trimmed) {
		baseStyle = guideCommandStyle
	}
	var b strings.Builder
	segmentStart := 0
	segmentFresh := lineStart >= freshStart && lineStart < freshEnd
	for i, r := range runes {
		fresh := lineStart+i >= freshStart && lineStart+i < freshEnd
		if i == 0 {
			segmentFresh = fresh
		} else if fresh != segmentFresh {
			writeAssistantDisplaySegment(&b, string(runes[segmentStart:i]), segmentFresh, freshAge, baseStyle)
			segmentStart = i
			segmentFresh = fresh
		}
		_ = r
	}
	writeAssistantDisplaySegment(&b, string(runes[segmentStart:]), segmentFresh, freshAge, baseStyle)
	return b.String()
}

// writeAssistantDisplaySegment implements the write assistant display segment operation.
func writeAssistantDisplaySegment(b *strings.Builder, text string, fresh bool, freshAge int, baseStyle lipgloss.Style) {
	if text == "" {
		return
	}
	if !fresh {
		b.WriteString(baseStyle.Render(text))
		return
	}
	b.WriteString(assistantRevealStyle(freshAge).Render(text))
}

// renderAssistantDisplayLineWithPrefix implements the render assistant display line with
// prefix operation.
func renderAssistantDisplayLineWithPrefix(prefix string, renderedLine string) string {
	if renderedLine == "" {
		return responseStyle.Render(prefix)
	}
	return responseStyle.Render(prefix) + renderedLine
}

// assistantRevealAnimationFrames implements the assistant reveal animation frames operation.
func assistantRevealAnimationFrames() int {
	return 6
}

// assistantRevealStyle implements the assistant reveal style operation.
func assistantRevealStyle(age int) lipgloss.Style {
	if age < 0 {
		age = 0
	}
	palette := []lipgloss.Color{"#7A8799", "#9BA8B8", "#BFD1E5", "#D7E8FF", "#EAF4FF", "#F7FBFF"}
	idx := age
	if idx >= len(palette) {
		idx = len(palette) - 1
	}
	style := lipgloss.NewStyle().Foreground(palette[idx])
	if age <= 1 {
		style = style.Faint(true).Italic(true)
	} else if age <= 3 {
		style = style.Italic(true)
	}
	return style
}

// renderAssistantStreamingStatusLine implements the render assistant streaming status line operation.
func renderAssistantStreamingStatusLine(entry bubbleEntry, frame int) string {
	return assistantBullet(entry, frame) + " " + animatedPhaseLabel("Writing", frame) + assistantSpeedSuffix(entry)
}

// isGuideLabelLine implements the is guide label line operation.
func isGuideLabelLine(line string) bool {
	switch strings.TrimSuffix(line, ":") {
	case "Guide", "Next", "Tips", "Recommended answers":
		return true
	default:
		return false
	}
}

// containsSlashCommand implements the contains slash command operation.
func containsSlashCommand(line string) bool {
	for _, field := range strings.Fields(line) {
		token := strings.Trim(field, " \t\r\n.,;:()[]{}<>\"'")
		if len(token) > 1 && strings.HasPrefix(token, "/") {
			return true
		}
	}
	return false
}

// looksLikeMarkdownContent implements the looks like markdown content operation.
func looksLikeMarkdownContent(content string) bool {
	content = strings.ReplaceAll(strings.TrimRight(content, "\r\n"), "\r\n", "\n")
	if strings.TrimSpace(content) == "" {
		return false
	}
	inFence := false
	for _, raw := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			return true
		}
		if inFence {
			continue
		}
		if markdownHeadingText(trimmed) != "" || isMarkdownRuleSource(trimmed) {
			return true
		}
		if strings.HasPrefix(trimmed, ">") {
			return true
		}
		if _, ok := markdownTaskItem(trimmed); ok {
			return true
		}
		if _, ok := markdownBulletItem(trimmed); ok {
			return true
		}
		if hasMarkdownInlineEmphasis(trimmed) {
			return true
		}
	}
	return false
}

// hasMarkdownInlineEmphasis implements the has markdown inline emphasis operation.
func hasMarkdownInlineEmphasis(text string) bool {
	if strings.Contains(text, "`") || strings.Contains(text, "**") || strings.Contains(text, "__") {
		return true
	}
	if strings.Contains(text, "](") && strings.Contains(text, "[") {
		return true
	}
	return false
}

// markdownDisplayContent implements the markdown display content operation.
func markdownDisplayContent(content string) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	out := make([]string, 0, len(lines))
	inFence := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			// Fenced code blocks should render as colored code, not as a visible
			// "Code (lang)" banner. The fence language is useful for future
			// highlighters, but the compact TUI display keeps the code itself as
			// the only visible content.
			inFence = !inFence
			continue
		}
		if inFence {
			if line == "" {
				out = append(out, "│")
			} else {
				out = append(out, "│ "+line)
			}
			continue
		}
		out = append(out, markdownDisplayLine(line))
	}
	return strings.Join(out, "\n")
}

// markdownDisplayLine implements the markdown display line operation.
func markdownDisplayLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ""
	}
	if heading := markdownHeadingText(trimmed); heading != "" {
		return heading
	}
	if isMarkdownRuleSource(trimmed) {
		return "────────────────────────"
	}
	if strings.HasPrefix(trimmed, ">") {
		quote := strings.TrimSpace(strings.TrimLeft(trimmed, ">"))
		return "│ " + stripMarkdownInlineEmphasis(quote)
	}
	if item, ok := markdownTaskItem(trimmed); ok {
		return item
	}
	if item, ok := markdownBulletItem(trimmed); ok {
		return item
	}
	return stripMarkdownInlineEmphasis(line)
}

// markdownHeadingText implements the markdown heading text operation.
func markdownHeadingText(trimmed string) string {
	count := 0
	for count < len(trimmed) && trimmed[count] == '#' {
		count++
	}
	if count == 0 || count > 6 || count >= len(trimmed) || trimmed[count] != ' ' {
		return ""
	}
	return stripMarkdownInlineEmphasis(strings.TrimSpace(trimmed[count:]))
}

// markdownTaskItem implements the markdown task item operation.
func markdownTaskItem(trimmed string) (string, bool) {
	if len(trimmed) < 6 {
		return "", false
	}
	marker := trimmed[:2]
	if marker != "- " && marker != "* " && marker != "+ " {
		return "", false
	}
	box := strings.ToLower(trimmed[2:5])
	if box != "[ ]" && box != "[x]" {
		return "", false
	}
	symbol := "☐"
	if box == "[x]" {
		symbol = "☑"
	}
	return symbol + " " + stripMarkdownInlineEmphasis(strings.TrimSpace(trimmed[5:])), true
}

// markdownBulletItem implements the markdown bullet item operation.
func markdownBulletItem(trimmed string) (string, bool) {
	if len(trimmed) >= 3 {
		marker := trimmed[:2]
		if marker == "- " || marker == "* " || marker == "+ " {
			return "• " + stripMarkdownInlineEmphasis(strings.TrimSpace(trimmed[2:])), true
		}
	}
	for i, r := range trimmed {
		if r < '0' || r > '9' {
			if i > 0 && i+1 < len(trimmed) && trimmed[i] == '.' && trimmed[i+1] == ' ' {
				return trimmed[:i+2] + stripMarkdownInlineEmphasis(strings.TrimSpace(trimmed[i+2:])), true
			}
			break
		}
	}
	return "", false
}

// stripMarkdownInlineEmphasis implements the strip markdown inline emphasis operation.
func stripMarkdownInlineEmphasis(text string) string {
	replacer := strings.NewReplacer("**", "", "__", "", "`", "")
	return replacer.Replace(text)
}

// isMarkdownRuleSource implements the is markdown rule source operation.
func isMarkdownRuleSource(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	first := trimmed[0]
	if first != '-' && first != '*' && first != '_' {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != first && trimmed[i] != ' ' {
			return false
		}
	}
	return true
}

// isMarkdownRuleLine implements the is markdown rule line operation.
func isMarkdownRuleLine(trimmed string) bool {
	if trimmed == "" {
		return false
	}
	for _, r := range trimmed {
		if r != '─' {
			return false
		}
	}
	return true
}

// isMarkdownCodeDisplayLine implements the is markdown code display line operation.
func isMarkdownCodeDisplayLine(trimmed string) bool {
	return trimmed == "Code" || strings.HasPrefix(trimmed, "Code (") || strings.HasPrefix(trimmed, "│")
}

// isMarkdownCodeAddedLine implements the is markdown code added line operation.
func isMarkdownCodeAddedLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "│ +") && !strings.HasPrefix(trimmed, "│ +++")
}

// isMarkdownCodeRemovedLine implements the is markdown code removed line operation.
func isMarkdownCodeRemovedLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "│ -") && !strings.HasPrefix(trimmed, "│ ---")
}

// markdownDisplayBaseStyle implements the markdown display base style operation.
func markdownDisplayBaseStyle(line string) (lipgloss.Style, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return responseStyle, false
	}
	switch {
	case isMarkdownRuleLine(trimmed):
		return ruleStyle, true
	case isMarkdownCodeAddedLine(trimmed):
		return diffAddStyle, true
	case isMarkdownCodeRemovedLine(trimmed):
		return diffRemoveStyle, true
	case trimmed == "Code" || strings.HasPrefix(trimmed, "Code (") || trimmed == "┄" || strings.HasPrefix(trimmed, "┄ "):
		return markdownCodeHeaderStyle, true
	case strings.HasPrefix(trimmed, "│"):
		return markdownQuoteStyle, true
	case strings.HasPrefix(trimmed, "  "):
		return markdownCodeStyle, true
	case strings.HasPrefix(trimmed, "● ") || looksLikeMarkdownDisplayHeading(trimmed):
		return markdownHeadingStyle, true
	case strings.HasPrefix(trimmed, "• "):
		return markdownBulletStyle, true
	case strings.HasPrefix(trimmed, "☐ "):
		return markdownTaskPendingStyle, true
	case strings.HasPrefix(trimmed, "☑ "):
		return markdownTaskDoneStyle, true
	case isMarkdownNumberedDisplayLine(trimmed):
		return markdownNumberedStyle, true
	default:
		return responseStyle, false
	}
}

// renderMarkdownDisplayStyledLine implements the render markdown display styled line operation.
func renderMarkdownDisplayStyledLine(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "│") && !isMarkdownCodeAddedLine(trimmed) && !isMarkdownCodeRemovedLine(trimmed) {
		return renderMarkdownCodeLine(line), true
	}
	style, ok := markdownDisplayBaseStyle(line)
	if !ok {
		return "", false
	}
	return style.Render(line), true
}

// renderMarkdownCodeLine implements the render markdown code line operation.
func renderMarkdownCodeLine(line string) string {
	idx := strings.Index(line, "│")
	if idx < 0 {
		return markdownCodeStyle.Render(line)
	}
	prefix := line[:idx] + "│"
	rest := line[idx+len("│"):]
	leading := ""
	for len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
		leading += rest[:1]
		rest = rest[1:]
	}
	return markdownCodeHeaderStyle.Render(prefix) + markdownCodeStyle.Render(leading) + syntaxColorMarkdownCode(rest)
}

// syntaxColorMarkdownCode implements the syntax color markdown code operation.
func syntaxColorMarkdownCode(code string) string {
	if code == "" {
		return markdownCodeStyle.Render(code)
	}
	goKeywords := map[string]bool{
		"break": true, "case": true, "chan": true, "const": true, "continue": true, "default": true,
		"defer": true, "else": true, "fallthrough": true, "for": true, "func": true, "go": true,
		"goto": true, "if": true, "import": true, "interface": true, "map": true, "package": true,
		"range": true, "return": true, "select": true, "struct": true, "switch": true, "type": true, "var": true,
		"nil": true, "true": true, "false": true,
	}
	var b strings.Builder
	for i := 0; i < len(code); {
		if strings.HasPrefix(code[i:], "//") {
			b.WriteString(markdownCodeCommentStyle.Render(code[i:]))
			break
		}
		ch := code[i]
		if ch == '"' || ch == '\'' || ch == '`' {
			end := i + 1
			escaped := false
			for end < len(code) {
				c := code[end]
				end++
				if escaped {
					escaped = false
					continue
				}
				if c == '\\' && ch != '`' {
					escaped = true
					continue
				}
				if c == ch {
					break
				}
			}
			b.WriteString(markdownCodeStringStyle.Render(code[i:end]))
			i = end
			continue
		}
		if isASCIIIdentStart(ch) {
			end := i + 1
			for end < len(code) && isASCIIIdentPart(code[end]) {
				end++
			}
			word := code[i:end]
			if goKeywords[word] {
				b.WriteString(markdownCodeKeywordStyle.Render(word))
			} else {
				b.WriteString(markdownCodeStyle.Render(word))
			}
			i = end
			continue
		}
		if ch >= '0' && ch <= '9' {
			end := i + 1
			for end < len(code) && ((code[end] >= '0' && code[end] <= '9') || code[end] == '.') {
				end++
			}
			b.WriteString(markdownCodeNumberStyle.Render(code[i:end]))
			i = end
			continue
		}
		b.WriteString(markdownCodeStyle.Render(code[i : i+1]))
		i++
	}
	return b.String()
}

// isASCIIIdentStart implements the is ascii ident start operation.
func isASCIIIdentStart(ch byte) bool {
	return (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || ch == '_'
}

// isASCIIIdentPart implements the is ascii ident part operation.
func isASCIIIdentPart(ch byte) bool {
	return isASCIIIdentStart(ch) || (ch >= '0' && ch <= '9')
}

// renderMarkdownToolDisplayLine implements the render markdown tool display line operation.
func renderMarkdownToolDisplayLine(line string) string {
	if styled, ok := renderMarkdownDisplayStyledLine(line); ok {
		return styled
	}
	return toolDoneBodyStyle.Render(line)
}

// isMarkdownNumberedDisplayLine implements the is markdown numbered display line operation.
func isMarkdownNumberedDisplayLine(trimmed string) bool {
	idx := 0
	for idx < len(trimmed) && trimmed[idx] >= '0' && trimmed[idx] <= '9' {
		idx++
	}
	return idx > 0 && idx+1 < len(trimmed) && trimmed[idx] == '.' && trimmed[idx+1] == ' '
}

// looksLikeMarkdownDisplayHeading implements the looks like markdown display heading operation.
func looksLikeMarkdownDisplayHeading(trimmed string) bool {
	if trimmed == "" || strings.ContainsAny(trimmed, "\t") {
		return false
	}
	if strings.HasPrefix(trimmed, "• ") || strings.HasPrefix(trimmed, "☐ ") || strings.HasPrefix(trimmed, "☑ ") || strings.HasPrefix(trimmed, "│") {
		return false
	}
	if isMarkdownRuleLine(trimmed) || isMarkdownNumberedDisplayLine(trimmed) || strings.HasPrefix(trimmed, "Code") {
		return false
	}
	words := strings.Fields(trimmed)
	return len(words) <= 6 && len([]rune(trimmed)) <= 72
}

// normalizeAssistantDisplayContent implements the normalize assistant display content operation.
func normalizeAssistantDisplayContent(content string) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}
	return strings.TrimLeft(content, " \t\r\n")
}

// assistantBullet implements the assistant bullet operation.
func assistantBullet(entry bubbleEntry, frame int) string {
	return doneBulletStyle.Render("●")
}

// assistantBulletFrame implements the assistant bullet frame operation.
func assistantBulletFrame(frame int) string {
	return "●"
}
