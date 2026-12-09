package tui

import "unicode/utf8"

const (
	escape = 0x1b
	// A control sequence: ESC [ parameters, intermediates, one final byte.
	csiIntroducer  = '['
	csiFinalFirst  = 0x40
	csiFinalLast   = 0x7e
	csiMiddleFirst = 0x20
	// SS3 is how a terminal in application-cursor mode spells the arrows.
	ss3Introducer = 'O'
)

// keySplitter cuts what the terminal sent into key presses. One read is not
// one key: keys typed fast, a held arrow or a paste arrive several to a read,
// and a sequence can arrive cut in two. Taking the read whole dropped all of
// the first and took the ESC of the second for the Escape key.
type keySplitter struct {
	// held is the start of a sequence whose rest has not arrived.
	held string
}

// feed returns the complete keys in what has arrived so far.
func (s *keySplitter) feed(chunk string) []string {
	data := s.held + chunk
	s.held = ""
	var keys []string
	for data != "" {
		_, size := utf8.DecodeRuneInString(data)
		complete := true
		if data[0] == escape {
			size, complete = sequenceLength(data)
		}
		if !complete {
			s.held = data
			break
		}
		keys = append(keys, spelled(data[:size]))
		data = data[size:]
	}
	return keys
}

// pending reports a sequence cut short: more may follow, or it was Escape.
func (s *keySplitter) pending() bool { return s.held != "" }

// flush gives up waiting. A lone ESC was the Escape key; a sequence that
// never finished is nothing.
func (s *keySplitter) flush() []string {
	held := s.held
	s.held = ""
	if held == keyEscape {
		return []string{keyEscape}
	}
	return nil
}

// sequenceLength is the length of the escape sequence data starts with, and
// whether all of it is there.
func sequenceLength(data string) (int, bool) {
	if len(data) == 1 {
		return 1, false
	}
	switch data[1] {
	case csiIntroducer:
		for i := 2; i < len(data); i++ {
			if c := data[i]; c >= csiFinalFirst && c <= csiFinalLast {
				return i + 1, true
			} else if c < csiMiddleFirst {
				// Not a sequence after all: what was read of it is dropped.
				return i, true
			}
		}
		return len(data), false
	case ss3Introducer:
		const length = 3
		return length, len(data) >= length
	case escape:
		return 1, true
	}
	// Alt with a key: one press, and none the popup knows.
	_, size := utf8.DecodeRuneInString(data[1:])
	return 1 + size, true
}

// spelled is a key as the popup names it: the arrows one way only.
func spelled(key string) string {
	if len(key) == 3 && key[0] == escape && key[1] == ss3Introducer && key[2] >= 'A' && key[2] <= 'D' {
		return string([]byte{escape, csiIntroducer, key[2]})
	}
	return key
}
