package mime

import (
	"regexp"
	"strings"
)

// attributionEnds are the endings of the line a mail client writes above the mail it
// quotes, such as "On Dec 3, 2026, Lena wrote:", in the languages most mail uses.
var attributionEnds = []string{
	"wrote:", "writes:", "a écrit :", "a écrit:", "schrieb:", "escribió:", "ha scritto:",
	"schreef:", "escreveu:", "написал:", "написала:", "napisał:",
}

// originalMessage matches the separator some clients put above a quoted or forwarded
// mail, such as "-----Original Message-----".
var originalMessage = regexp.MustCompile(`(?i)^-{2,}\s*(original message|forwarded message)\s*-{2,}$`)

// SplitQuoted splits plain text into the message's own words and the earlier mail it
// quotes: lines that start with ">", the attribution line above them, and everything
// after a reply header ("From:" followed by "Sent:" or "Date:") or an original-message
// separator. The quote marks are taken off the quoted lines.
func SplitQuoted(text string) (own, quoted string) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	isQuoted := make([]bool, len(lines))

	for i, line := range lines {
		if strings.HasPrefix(strings.TrimLeft(line, " "), ">") {
			isQuoted[i] = true
		}
	}

	for i := range lines {
		if isQuoted[i] {
			continue
		}

		if originalMessage.MatchString(strings.TrimSpace(lines[i])) || isReplyHeader(lines, i) {
			for j := i; j < len(lines); j++ {
				isQuoted[j] = true
			}

			break
		}
	}

	markAttributions(lines, isQuoted)

	var ownLines, quotedLines []string
	for i, line := range lines {
		if isQuoted[i] {
			quotedLines = append(quotedLines, unquote(line))
		} else {
			ownLines = append(ownLines, line)
		}
	}

	return trimBlankLines(ownLines), trimBlankLines(quotedLines)
}

// markAttributions marks the attribution line above each quoted block, which may wrap
// onto a second line, with blank lines allowed between it and the block.
func markAttributions(lines []string, isQuoted []bool) {
	for i := 1; i < len(lines); i++ {
		if !isQuoted[i] || isQuoted[i-1] {
			continue
		}

		j := i - 1
		for j >= 0 && !isQuoted[j] && strings.TrimSpace(lines[j]) == "" {
			j--
		}

		if j < 0 || isQuoted[j] || !isAttribution(lines[j]) {
			continue
		}

		start := j
		if j > 0 && !isQuoted[j-1] && strings.TrimSpace(lines[j-1]) != "" && isAttribution(lines[j-1]+" "+lines[j]) && looksLikeAttributionStart(lines[j-1]) {
			start = j - 1
		}

		for k := start; k < i; k++ {
			isQuoted[k] = true
		}
	}
}

func isAttribution(line string) bool {
	line = strings.TrimSpace(line)
	for _, end := range attributionEnds {
		if strings.HasSuffix(line, end) {
			return true
		}
	}

	return false
}

func looksLikeAttributionStart(line string) bool {
	first, _, _ := strings.Cut(strings.TrimSpace(line), " ")
	switch strings.ToLower(first) {
	case "on", "le", "am", "el", "il", "op", "em", "в", "w", "dnia":
		return true
	}

	return false
}

// isReplyHeader reports whether line i starts a reply header: a "From:" line followed
// within a few lines by "Sent:" or "Date:".
func isReplyHeader(lines []string, i int) bool {
	if !hasFieldPrefix(lines[i], "from:") {
		return false
	}

	for j := i + 1; j < len(lines) && j <= i+4; j++ {
		if hasFieldPrefix(lines[j], "sent:") || hasFieldPrefix(lines[j], "date:") {
			return true
		}
	}

	return false
}

func hasFieldPrefix(line, field string) bool {
	line = strings.TrimLeft(line, " *")
	return len(line) >= len(field) && strings.EqualFold(line[:len(field)], field)
}

// unquote takes the quote marks, with the space after each, off a quoted line.
func unquote(line string) string {
	rest := strings.TrimLeft(line, " ")
	if !strings.HasPrefix(rest, ">") {
		return line
	}

	for strings.HasPrefix(rest, ">") {
		rest = strings.TrimPrefix(rest[1:], " ")
	}

	return rest
}

func trimBlankLines(lines []string) string {
	start, end := 0, len(lines)
	for start < end && strings.TrimSpace(lines[start]) == "" {
		start++
	}

	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}

	out := make([]string, 0, end-start)
	for _, line := range lines[start:end] {
		out = append(out, strings.TrimRight(line, " \t"))
	}

	return strings.Join(out, "\n")
}
