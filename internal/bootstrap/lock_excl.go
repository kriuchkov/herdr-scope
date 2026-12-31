//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// lockStale is the age past which a lock file belonged to a process that died
// holding it.
const lockStale = time.Minute

// acquire creates path exclusively and returns what removes it. A lock older
// than lockStale is broken.
func acquire(ctx context.Context, path string) (func(), error) {
	deadline := time.Now().Add(lockWait)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
			_ = f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		if info, statErr := os.Stat(path); statErr == nil && time.Since(info.ModTime()) > lockStale {
			_ = os.Remove(path)
			continue
		}
		if err = waitTurn(ctx, path, deadline); err != nil {
			return nil, err
		}
	}
}
