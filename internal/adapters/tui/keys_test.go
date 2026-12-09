package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOneReadIsCutIntoKeys(t *testing.T) {
	var s keySplitter
	assert.Equal(t, []string{"j", "j"}, s.feed("jj"), "two keys typed inside one read")
	assert.Equal(t, []string{keyDown, keyDown, keyUp}, s.feed(keyDown+keyDown+keyUp), "a held arrow")
	assert.Equal(t, []string{"5", keyEnter}, s.feed("5\r"), "a number and its Enter")
	assert.Equal(t, []string{"ж", "✓", "x"}, s.feed("ж✓x"), "a paste is typed a character at a time")
	assert.Equal(t, []string{keyUp, keyDown, keyRight, keyLeft}, s.feed("\x1bOA\x1bOB\x1bOC\x1bOD"), "application-mode arrows are arrows")
	assert.Equal(t, []string{"\x1b[1;5A", "q"}, s.feed("\x1b[1;5Aq"), "a sequence with parameters is one key")
	assert.Equal(t, []string{"\x1bx"}, s.feed("\x1bx"), "Alt with a key is one press, not Escape then x")
	assert.Equal(t, []string{keyEscape, keyDown}, s.feed("\x1b"+keyDown), "Escape, then an arrow")
	assert.False(t, s.pending())
}

// A sequence cut between two reads: its ESC is not the Escape key, which
// closed the popup on an arrow.
func TestASequenceCutInTwoIsStillOneKey(t *testing.T) {
	var s keySplitter
	assert.Empty(t, s.feed("\x1b"))
	assert.True(t, s.pending(), "it may be the start of a sequence")
	assert.Equal(t, []string{keyDown}, s.feed("[B"))
	assert.False(t, s.pending())

	assert.Equal(t, []string{"j"}, s.feed("j\x1b[1"))
	assert.Equal(t, []string{"\x1b[1;2C"}, s.feed(";2C"))

	assert.Empty(t, s.feed("\x1b"))
	assert.Equal(t, []string{keyEscape}, s.flush(), "nothing followed: it was Escape")
	assert.False(t, s.pending())
	assert.Empty(t, s.feed("\x1b["))
	assert.Empty(t, s.flush(), "a sequence that never finished is nothing")
}
