package bootstrap

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Several state-starts can run at once — the startup hook, the watchdog on
// every agent detection, an action — and each may run first-run setup, which
// edits Herdr's config.toml. They take turns through a lock file.
const (
	lockWait = 15 * time.Second
	lockPoll = 50 * time.Millisecond
)

// withLock runs fn while holding <dir>/<name>; how the file is held is the
// platform's (acquire).
func withLock(ctx context.Context, dir, name string, fn func() error) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("lock dir: %w", err)
	}
	release, err := acquire(ctx, filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer release()
	return fn()
}

// waitTurn sleeps one poll; an error ends the wait: the deadline passed or
// ctx ended.
func waitTurn(ctx context.Context, path string, deadline time.Time) error {
	if time.Now().After(deadline) {
		return fmt.Errorf("lock %s: still held after %s", path, lockWait)
	}
	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // cancellation
	case <-time.After(lockPoll):
		return nil
	}
}
