package config

import (
	"strings"
	"unicode/utf8"
)

// tomlLine is one line of a TOML file and what the scanner made of it. Lines
// are read on a masked copy, so nothing inside a string or a comment is taken
// for structure, and edited verbatim.
type tomlLine struct {
	// text is the line as written, line ending included.
	text string
	// code is the masked line without its comment and line ending.
	code string
	// table is the table in force; empty before the first header.
	table string
	// head: the line is a [table] or [[table]] header.
	head bool
	// list: the table in force is an array of tables.
	list bool
	// key is the normalised key when an assignment starts on this line.
	key string
	// more: the line continues the value above (an array, a multi-line string).
	more bool
}

const bom = "\uFEFF"

// scan reads text line by line.
func scan(text string) []tomlLine {
	if text == "" {
		return nil
	}
	raws := strings.SplitAfter(text, "\n")
	if raws[len(raws)-1] == "" {
		raws = raws[:len(raws)-1]
	}
	codes := strings.Split(mask(text), "\n")
	lines := make([]tomlLine, len(raws))
	brackets := func(s string) int { return strings.Count(s, "[") - strings.Count(s, "]") }
	table, list, open := "", false, 0
	for i, raw := range raws {
		code := ""
		if i < len(codes) {
			code = strings.TrimSuffix(codes[i], "\r")
		}
		line := tomlLine{text: raw, code: code}
		trimmed := strings.TrimSpace(strings.TrimPrefix(code, bom))
		if open > 0 || strings.HasPrefix(code, held) {
			line.more = true
			open = max(0, open+brackets(trimmed))
		} else if m := headerLine.FindStringSubmatch(trimmed); m != nil {
			line.head = true
			table, list = keyPath(m[1]), strings.HasPrefix(trimmed, "[[")
		} else if m = keyLine.FindStringSubmatch(trimmed); m != nil {
			line.key = keyPath(m[1])
			open = max(0, brackets(trimmed[len(m[0])-len(m[2]):]))
		}
		line.table, line.list = table, list
		lines[i] = line
	}
	return lines
}

func joinLines(lines []tomlLine) string {
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(line.text)
	}
	return b.String()
}

// findKey is the line that assigns key in table, however it is spelt: under
// the table's header, or dotted from a parent or the top level. -1 when no
// line does.
func findKey(lines []tomlLine, table, key string) int {
	want := key
	if table != "" {
		want = table + "." + key
	}
	for i, line := range lines {
		if line.key == "" || line.list {
			continue
		}
		have := line.key
		if line.table != "" {
			have = line.table + "." + have
		}
		if have == want {
			return i
		}
	}
	return -1
}

// findHeader is the line of table's own header, -1 without one.
func findHeader(lines []tomlLine, table string) int {
	for i, line := range lines {
		if line.head && !line.list && line.table == table {
			return i
		}
	}
	return -1
}

// hasTable reports whether text declares table, by a header or otherwise.
func hasTable(text, table string) bool {
	return findHeader(scan(text), table) >= 0 || claimsTable(text, table)
}

// valueEnd is the line after the value that starts on line i.
func valueEnd(lines []tomlLine, i int) int {
	end := i + 1
	for end < len(lines) && lines[end].more {
		end++
	}
	return end
}

// parts splits an assignment's line as written: everything up to the value,
// the value, and what follows it — spaces, a comment, the line ending.
func (l tomlLine) parts() (string, string, string) {
	eq := strings.IndexByte(l.code, '=')
	if eq < 0 {
		return l.text, "", ""
	}
	from := eq + 1
	for from < len(l.code) && (l.code[from] == ' ' || l.code[from] == '\t') {
		from++
	}
	to := max(from, len(strings.TrimRight(l.code, " \t")))
	runes := []rune(l.text)
	a := min(len(runes), utf8.RuneCountInString(l.code[:from]))
	b := min(len(runes), utf8.RuneCountInString(l.code[:to]))
	return string(runes[:a]), string(runes[a:b]), string(runes[b:])
}

// lineEnding is the line ending the file uses.
func lineEnding(lines []tomlLine) string {
	if len(lines) > 0 && strings.HasSuffix(lines[0].text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

// isBeginMarker reports a managed block's opening marker line.
func isBeginMarker(line string) bool {
	return strings.HasPrefix(line, "# >>> HERDR-SCOPE-BEGIN ")
}

// sectionEnd is where a new key of the section starting at line from goes:
// after its last line that is not blank. The section stops at the next header
// and at a managed block, so a key never lands in a block Scope rewrites.
func sectionEnd(lines []tomlLine, from int) int {
	end := from
	for i := from; i < len(lines); i++ {
		if !lines[i].more && (lines[i].head || isBeginMarker(lines[i].text)) {
			break
		}
		if strings.TrimSpace(lines[i].text) != "" {
			end = i + 1
		}
	}
	return end
}

// setValue rewrites the value that starts on line i and keeps the rest of the
// line: its indentation, the key as spelt, a trailing comment, the line ending.
func setValue(lines []tomlLine, i int, value string) string {
	end := valueEnd(lines, i)
	lead, _, trail := lines[i].parts()
	if end > i+1 {
		// A value over several lines is replaced whole; only the last line's
		// ending is left of it.
		last := lines[end-1].text
		trail = last[len(strings.TrimRight(last, "\r\n")):]
	}
	return joinLines(lines[:i]) + lead + value + trail + joinLines(lines[end:])
}

// insertLine puts content on a line of its own before line at; gap adds a
// blank line after it.
func insertLine(lines []tomlLine, at int, content string, gap bool) string {
	eol := lineEnding(lines)
	head := joinLines(lines[:at])
	if head != "" && !strings.HasSuffix(head, "\n") {
		// The file's last line has no line ending, and neither will the line
		// that becomes its last.
		return head + eol + content
	}
	content += eol
	if gap {
		content += eol
	}
	return head + content + joinLines(lines[at:])
}

// editKeys applies edits to table's keys; the empty table is the top level.
// A key is rewritten where it stands. A new one goes at the end of the
// table's section — for a table declared only by dotted keys, beside them at
// the top level. False when the file has no such table: nothing was changed.
func editKeys(text, table string, edits []edit) (string, bool) {
	if table != "" && !hasTable(text, table) {
		return text, false
	}
	for _, e := range edits {
		lines := scan(text)
		i := findKey(lines, table, e.Key)
		switch {
		case i >= 0 && e.Delete:
			text = dropLines(lines, i, valueEnd(lines, i))
		case i >= 0:
			text = setValue(lines, i, e.Value)
		case e.Delete:
		default:
			text = addKey(lines, table, e)
		}
	}
	return text, true
}

// dropLines removes lines from..to. Taking the file's last line, which had no
// line ending, takes the ending of the line before it as well: the file ends
// as it did before that line was added.
func dropLines(lines []tomlLine, from, to int) string {
	head := joinLines(lines[:from])
	if to == len(lines) && !strings.HasSuffix(lines[to-1].text, "\n") {
		head = strings.TrimSuffix(strings.TrimSuffix(head, "\n"), "\r")
	}
	return head + joinLines(lines[to:])
}

func addKey(lines []tomlLine, table string, e edit) string {
	if header := findHeader(lines, table); table != "" && header >= 0 {
		return insertLine(lines, sectionEnd(lines, header+1), e.Key+" = "+e.Value, false)
	}
	key := e.Key
	if table != "" {
		key = table + "." + key
	}
	at := sectionEnd(lines, 0)
	// A top-level key right above a header would read as that table's comment
	// block; a blank line keeps them apart.
	return insertLine(lines, at, key+" = "+e.Value, at < len(lines) && lines[at].head)
}

// editTable rewrites keys of `[table]`; false when the table is absent.
func editTable(text, table string, edits []edit) (string, bool) {
	return editKeys(text, table, edits)
}

// editTopLevel rewrites keys before the first table header; new keys are
// added to that region so they never land inside a table by accident.
func editTopLevel(text string, edits []edit) string {
	text, _ = editKeys(text, "", edits)
	return text
}

// themeRaw is the right-hand side of a key in Herdr's `[theme]` as written —
// quotes and all, minus a trailing comment — so it can be written back
// verbatim.
func themeRaw(text, key string) (string, bool) {
	lines := scan(text)
	i := findKey(lines, tableTheme, key)
	if i < 0 || valueEnd(lines, i) > i+1 {
		return "", false
	}
	_, value, _ := lines[i].parts()
	return value, value != ""
}

// themeValue is the string a key in `[theme]` holds, in either quoting.
func themeValue(text, key string) (string, bool) {
	raw, ok := themeRaw(text, key)
	if !ok || len(raw) < 3 {
		return "", false
	}
	quote := raw[0]
	if (quote != '"' && quote != '\'') || raw[len(raw)-1] != quote || strings.ContainsRune(raw[1:len(raw)-1], rune(quote)) {
		return "", false
	}
	return raw[1 : len(raw)-1], true
}
