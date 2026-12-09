package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithLockSerialises(t *testing.T) {
	dir := t.TempDir()
	var inside, overlaps, runs atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			err := withLock(context.Background(), dir, "x.lock", func() error {
				if inside.Add(1) > 1 {
					overlaps.Add(1)
				}
				time.Sleep(10 * time.Millisecond)
				inside.Add(-1)
				runs.Add(1)
				return nil
			})
			assert.NoError(t, err)
		})
	}
	wg.Wait()
	assert.Equal(t, int32(8), runs.Load())
	assert.Zero(t, overlaps.Load(), "two holders at once")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, withLock(ctx, dir, "x.lock", func() error { return nil }), "the lock is released")
}

// A lock file left by a process that died holding it. Judging it by its age
// and removing it let two waiters each remove the other's fresh lock and both
// go in; a lock the kernel drops with its holder leaves nothing to break.
func TestWithLockAfterADeadHolder(t *testing.T) {
	for range 20 {
		dir := t.TempDir()
		path := filepath.Join(dir, "x.lock")
		require.NoError(t, os.WriteFile(path, []byte("1\n"), 0o600))
		old := time.Now().Add(-time.Hour)
		require.NoError(t, os.Chtimes(path, old, old))
		var inside, overlaps, runs atomic.Int32
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range 4 {
			wg.Go(func() {
				<-start
				err := withLock(context.Background(), dir, "x.lock", func() error {
					if inside.Add(1) > 1 {
						overlaps.Add(1)
					}
					time.Sleep(2 * time.Millisecond)
					inside.Add(-1)
					runs.Add(1)
					return nil
				})
				assert.NoError(t, err)
			})
		}
		close(start)
		wg.Wait()
		require.Equal(t, int32(4), runs.Load(), "a lock left by a dead process does not block")
		require.Zero(t, overlaps.Load(), "two holders at once")
	}
}

func TestWithLockGivesUpWithItsContext(t *testing.T) {
	dir := t.TempDir()
	held := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- withLock(context.Background(), dir, "x.lock", func() error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	ctx, cancel := context.WithTimeout(context.Background(), 3*lockPoll)
	defer cancel()
	err := withLock(ctx, dir, "x.lock", func() error { return nil })
	require.ErrorIs(t, err, context.DeadlineExceeded)
	close(release)
	require.NoError(t, <-done)
}
