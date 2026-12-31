package bootstrap

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validate(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := configCommand(func() *Runtime {
		t.Fatal("a named file needs no runtime")
		return nil
	})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SilenceUsage = true
	cmd.SetArgs(append([]string{"validate"}, args...))
	err := cmd.Execute()
	return out.String(), err
}

// A check that says ok for a path that does not exist, or for a key nobody
// reads, tells a typo it is fine.
func TestConfigValidateReportsWhatItCannotCheck(t *testing.T) {
	dir := t.TempDir()
	_, err := validate(t, "--file", filepath.Join(dir, "confg.toml"))
	require.ErrorIs(t, err, os.ErrNotExist, "a named file that is not there is a mistyped path")

	good := filepath.Join(dir, "good.toml")
	require.NoError(t, os.WriteFile(good, []byte("variant = \"text\"\n\n[colors]\nactive_row_bg_dark = \"#000000\"\n"), 0o600))
	out, err := validate(t, "--file", good)
	require.NoError(t, err)
	assert.Contains(t, out, "ok")

	typo := filepath.Join(dir, "typo.toml")
	require.NoError(t, os.WriteFile(typo, []byte("varaint = \"text\"\ndisplay = 5\n\n[observer]\nheartbeat = \"1s\"\n"), 0o600))
	out, err = validate(t, "--file", typo)
	require.ErrorContains(t, err, "3 problem(s)")
	assert.Contains(t, out, "varaint is not a key Scope reads")
	assert.Contains(t, out, "display must be a table")
	assert.Contains(t, out, "observer.heartbeat is not a key Scope reads")
}
