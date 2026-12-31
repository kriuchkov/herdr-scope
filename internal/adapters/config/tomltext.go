// Package config owns Scope's two configuration files: the plugin's own
// config.toml (settings) and the managed blocks inside Herdr's config.toml.
// Herdr's file is the user's: it is edited as text, line by line, never
// parsed and re-serialised, so comments and ordering survive.
package config

import (
	"regexp"
	"strings"
)

// edit is one key edit: a verbatim TOML value, or Delete.
type edit struct {
	Key    string
	Value  string
	Delete bool
}

// findFence locates a block by its marker lines: from the start of the start
// marker to the end of the end marker, its line ending left out. Both markers
// must be lines of their own — one quoted in a comment or a string is not a
// marker — and a start marker whose end marker is gone fences nothing.
func findFence(text, start, end string) (int, int, bool) {
	from, offset := -1, 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		content := strings.TrimSuffix(line, "\n")
		switch marker := strings.TrimRight(content, " \t\r"); {
		case from < 0 && marker == start:
			from = offset
		case from >= 0 && marker == end:
			return from, offset + len(content), true
		}
		offset += len(line)
	}
	return 0, 0, false
}

// hasFence reports whether text holds the block the markers fence.
func hasFence(text, start, end string) bool {
	_, _, ok := findFence(text, start, end)
	return ok
}

// newlinesBefore widens a span's start over the newlines in front of it, up
// to limit of them.
func newlinesBefore(text string, at, limit int) int {
	for n := 0; at > 0 && text[at-1] == '\n' && n < limit; n++ {
		at--
	}
	return at
}

// upsertTail replaces the block between the start and end marker lines where
// it stands, or appends it at the end of the file after a blank line. The
// file's own ending is left as it is — a last line without a newline stays
// the last thing before the blank line, and the block then ends the file
// without one too — so dropBlock can give the text back to the byte.
func upsertTail(text, start, end, body string) string {
	if from, to, ok := findFence(text, start, end); ok {
		return text[:from] + body + text[to:]
	}
	switch {
	case text == "":
		return body + "\n"
	case strings.HasSuffix(text, "\n"):
		return text + "\n" + body + "\n"
	}
	return text + "\n\n" + body
}

// dropBlock removes the block between the markers and what upsertTail put
// around it — the blank line in front and the newline behind, or both
// newlines in front of a block that ends the file without one — so an append
// followed by a drop gives back the text it started from, whatever order
// several blocks go in.
func dropBlock(text, start, end string) string {
	from, to, ok := findFence(text, start, end)
	if !ok {
		return text
	}
	if to == len(text) {
		const separator = 2
		return text[:newlinesBefore(text, from, separator)]
	}
	// to is before the end marker's own newline.
	return text[:newlinesBefore(text, from, 1)] + text[to+1:]
}

// dropInline removes a block written inside a table (the tab-bar block, put
// right under [ui]'s header): the block and the one newline in front of it,
// nothing else.
func dropInline(text, start, end string) string {
	from, to, ok := findFence(text, start, end)
	if !ok {
		return text
	}
	return text[:newlinesBefore(text, from, 1)] + text[to:]
}

// replaceFence swaps the block between the markers for body, in place.
func replaceFence(text, start, end, body string) string {
	from, to, ok := findFence(text, start, end)
	if !ok {
		return text
	}
	return text[:from] + body + text[to:]
}

// filler replaces what a string or comment holds that the scanner below
// could mistake for structure. Not an underscore: that would let a quoted
// "rows#by#agent" read as the bare key rows_by_agent.
const filler = '·'

// neutralize makes every string and comment inert: a comment is dropped, and
// inside a string each bracket, '#', '=', '.', backslash or newline becomes
// the filler. Quotes stay, so a quoted key is still a quoted key. One pass
// over characters, because TOML strings do not respect lines.
func neutralize(text string) string { return inert(text, false) }

// held opens a line that starts inside a multi-line string.
const held = "\x00"

// mask is neutralize with the file's lines kept, for a scanner that goes line
// by line: a newline inside a multi-line string stays a newline, and the line
// after it starts with held. Outside comments a masked line has as many
// characters as the line it stands for.
func mask(text string) string { return inert(text, true) }

func inert(text string, lines bool) string {
	runes := []rune(text)
	var out strings.Builder
	i := 0
	opens := func(delimiter string) bool {
		return strings.HasPrefix(string(runes[i:min(i+len(delimiter), len(runes))]), delimiter)
	}
	str := func(delimiter string, escapes bool) {
		out.WriteString(delimiter)
		i += len([]rune(delimiter))
		single := len(delimiter) == 1
		for i < len(runes) && !opens(delimiter) {
			c := runes[i]
			if single && c == '\n' {
				break
			}
			switch {
			case lines && c == '\n':
				out.WriteString("\n" + held)
			case escapes && c == '\\' && i+1 < len(runes) && (!lines || runes[i+1] != '\n'):
				// The escaped character goes with it, except a line end mask keeps.
				out.WriteString(string(filler) + string(filler))
				i++
			case strings.ContainsRune("[]#=.\\\r\n", c):
				out.WriteRune(filler)
			default:
				out.WriteRune(c)
			}
			i++
		}
		if i < len(runes) && opens(delimiter) {
			out.WriteString(delimiter)
			i += len([]rune(delimiter))
			// Up to two more quotes belong to the string, not what follows.
			for extra := 0; !single && extra < 2 && i < len(runes) && runes[i] == rune(delimiter[0]); extra++ {
				out.WriteRune(filler)
				i++
			}
		}
	}
	for i < len(runes) {
		c := runes[i]
		switch {
		case c == '#':
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
		case opens(`"""`):
			str(`"""`, true)
		case c == '"':
			str(`"`, true)
		case opens(`'''`):
			str(`'''`, false)
		case c == '\'':
			str(`'`, false)
		default:
			out.WriteRune(c)
			i++
		}
	}
	return out.String()
}

// keyPath normalises a dotted key: whitespace and quotes dropped.
func keyPath(raw string) string {
	parts := strings.Split(raw, ".")
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if len(part) >= 2 && (part[0] == '"' && part[len(part)-1] == '"' || part[0] == '\'' && part[len(part)-1] == '\'') {
			part = part[1 : len(part)-1]
		}
		parts[i] = part
	}
	return strings.Join(parts, ".")
}

var (
	headerLine = regexp.MustCompile(`^\[\[?\s*([^\]]+?)\s*\]\]?\s*$`)
	keyLine    = regexp.MustCompile(`^((?:[A-Za-z0-9_-]+|"[^"]*"|'[^']*')(?:\s*\.\s*(?:[A-Za-z0-9_-]+|"[^"]*"|'[^']*'))*)\s*=\s*(\{?)`)
)

// claimsTable reports whether text declares table in any form TOML allows —
// a header, a dotted key under a parent header or at the top level, an
// inline table on the way down. Each makes a later `[table]` header a parse
// error. A sub-table header is not a claim: TOML lets the parent be declared
// after it.
func claimsTable(text, table string) bool {
	under := table + "."
	current := ""
	open := 0
	brackets := func(s string) int { return strings.Count(s, "[") - strings.Count(s, "]") }
	for raw := range strings.SplitSeq(neutralize(text), "\n") {
		line := strings.TrimSpace(raw)
		if open > 0 {
			open += brackets(line)
			continue
		}
		if m := headerLine.FindStringSubmatch(line); m != nil {
			current = keyPath(m[1])
			if current == table {
				return true
			}
			continue
		}
		m := keyLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		open = max(0, brackets(line[len(m[0])-len(m[2]):]))
		// Only the key's own segments define tables; the header's parents
		// stay open to a declaration later on.
		if current != "" && !strings.HasPrefix(table, current+".") {
			continue
		}
		full := keyPath(m[1])
		if current != "" {
			full = current + "." + full
		}
		if full == table || strings.HasPrefix(full, under) {
			return true
		}
		// An inline table is closed when its line ends: nothing can be added
		// to it or beneath it later.
		if m[2] != "" && strings.HasPrefix(table, full+".") {
			return true
		}
	}
	return false
}

// tomlString quotes s as a TOML basic string, escaping what TOML requires and
// anything that would be invisible in the file (private-use glyphs included).
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f || (r >= 0xE000 && r <= 0xF8FF) || r == 0x200b:
			b.WriteString(`\u` + strings.ToUpper(hex4(r)))
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func hex4(r rune) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[r>>12&0xf], digits[r>>8&0xf], digits[r>>4&0xf], digits[r&0xf]})
}
