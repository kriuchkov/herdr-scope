//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package control

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// hold takes the endpoint's instance lock: an advisory lock on a file beside
// the socket, kept for as long as the daemon lives and dropped by the kernel
// when it dies, however it dies. busy means a live daemon has it.
//
// The socket alone cannot say who owns it. A stale one is settled by asking
// and then removing it, and two daemons starting together both ask, both hear
// nothing, and the second removes the socket the first has just bound.
//
// A file system that cannot lock leaves the endpoint to that older check.
func hold(endpoint string) (func(), bool) {
	if err := os.MkdirAll(filepath.Dir(endpoint), 0o700); err != nil {
		return func() {}, false
	}
	f, err := os.OpenFile(endpoint+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, false
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return func() {}, errors.Is(err, syscall.EWOULDBLOCK)
	}
	// The file stays: removing it would let a third daemon lock a new one
	// while this lock is still held on the old.
	return func() { _ = f.Close() }, false
}
