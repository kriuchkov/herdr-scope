//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package control

// hold is the instance lock where the endpoint is one already: a named pipe
// has a single first instance and vanishes with its owner.
func hold(string) (func(), bool) { return func() {}, false }
