package source

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxCleanRunes = 20000

var (
	blockTags = map[string]bool{
		"br": true, "p": true, "div": true, "li": true, "ul": true, "ol": true, "tr": true,
		"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
		"section": true, "article": true, "blockquote": true,
	}
	listTags   = map[string]bool{"li": true, "ul": true, "ol": true, "tr": true}
	blankLines = regexp.MustCompile(`\n{3,}`)
	inlineGaps = regexp.MustCompile(`[ \t]+`)
)

func Clean(s string) string {
	if !strings.Contains(s, "<") && strings.Contains(s, "&lt;") {
		s = html.UnescapeString(s)
	}
	text := html.UnescapeString(stripTags(s))
	text = strings.ReplaceAll(text, " ", " ")
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(inlineGaps.ReplaceAllString(line, " "))
	}
	text = strings.TrimSpace(blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
	return capRunes(text, maxCleanRunes)
}

func capRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n]))
}

func stripTags(s string) string {
	var b strings.Builder
	for len(s) > 0 {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:i])
		s = s[i:]
		if strings.HasPrefix(s, "<!--") {
			end := strings.Index(s[4:], "-->")
			if end < 0 {
				break
			}
			s = s[4+end+3:]
			continue
		}
		if len(s) < 2 || (s[1] != '/' && !unicode.IsLetter(rune(s[1]))) {
			b.WriteByte('<')
			s = s[1:]
			continue
		}
		end := strings.IndexByte(s, '>')
		if end < 0 {
			b.WriteString(s)
			break
		}
		name, closing := tagName(s[1:end])
		s = s[end+1:]
		if (name == "script" || name == "style") && !closing {
			s = skipPast(s, "</"+name)
			continue
		}
		if blockTags[name] {
			if !listTags[name] || !strings.HasSuffix(b.String(), "\n") {
				b.WriteByte('\n')
			}
			if name == "li" && !closing {
				b.WriteString("- ")
			}
		}
	}
	return b.String()
}

func tagName(inner string) (string, bool) {
	closing := strings.HasPrefix(inner, "/")
	inner = strings.TrimPrefix(inner, "/")
	end := strings.IndexFunc(inner, func(r rune) bool {
		return unicode.IsSpace(r) || r == '/'
	})
	if end >= 0 {
		inner = inner[:end]
	}
	return strings.ToLower(inner), closing
}

func skipPast(s, marker string) string {
	idx := strings.Index(strings.ToLower(s), marker)
	if idx < 0 {
		return ""
	}
	rest := s[idx:]
	end := strings.IndexByte(rest, '>')
	if end < 0 {
		return ""
	}
	return rest[end+1:]
}
