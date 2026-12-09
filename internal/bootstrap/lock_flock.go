//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"time"
)

// acquire takes an advisory lock on path and returns what releases it. The
// kernel drops the lock when its holder dies, so there is no stale lock to
// judge by its age and break — the step where two waiters could each remove
// the other's fresh lock and both go in. The file itself stays: removing it
// would let the next process lock a new file beside a lock still held.
func acquire(ctx context.Context, path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	deadline := time.Now().Add(lockWait)
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			_ = f.Close()
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		if err = waitTurn(ctx, path, deadline); err != nil {
			_ = f.Close()
			return nil, err
		}
	}
	// Who holds it, for whoever looks.
	if f.Truncate(0) == nil {
		_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	}
	return func() { _ = f.Close() }, nil
}
