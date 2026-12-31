//go:build !windows

package control

import (
	"context"
	"net"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kriuchkov/herdr-scope/internal/ports"
)

func TestALongRuntimeDirGetsAShortEndpoint(t *testing.T) {
	long := "/Users/someone-with-a-long-name/.local/state/herdr/plugins/kriuchkov.herdr-scope/runtime-a-named-session"
	at := Endpoint(long, "")
	assert.LessOrEqual(t, len(at), maxSocketPath)
	assert.Equal(t, at, Endpoint(long, ""), "the same session always gets the same endpoint")
	assert.NotEqual(t, at, Endpoint(long+"-2", ""), "another session gets another")
	serve(t, at, func(context.Context, ports.ControlRequest) ports.ControlReply { return ports.ControlReply{OK: true} })
	reply, err := Client{Endpoint: at}.Request(context.Background(), ports.ControlRequest{Cmd: ports.ControlPing})
	require.NoError(t, err)
	assert.True(t, reply.OK)
}

// Daemons started together over a crashed daemon's socket: each asked it,
// heard nothing, removed it and bound — the second removing the socket the
// first had just bound, so two daemons ran and one could not be reached.
func TestOnlyOneDaemonTakesAStaleSocket(t *testing.T) {
	for range 100 {
		at := endpoint(t)
		l, err := net.Listen("unix", at)
		require.NoError(t, err)
		l.(*net.UnixListener).SetUnlinkOnClose(false)
		require.NoError(t, l.Close())

		const starters = 4
		servers := make(chan *Server, starters)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range starters {
			wg.Go(func() {
				<-start
				server, listenErr := Listen(context.Background(), at)
				if listenErr != nil {
					assert.ErrorIs(t, listenErr, ErrAlreadyRunning)
					return
				}
				servers <- server
			})
		}
		close(start)
		wg.Wait()
		require.Len(t, servers, 1, "exactly one daemon owns the endpoint")
		owner := <-servers

		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			_ = owner.Serve(ctx, func(context.Context, ports.ControlRequest) ports.ControlReply { return ports.ControlReply{OK: true} })
		}()
		reply, err := Client{Endpoint: at}.Request(context.Background(), ports.ControlRequest{Cmd: ports.ControlPing})
		require.NoError(t, err, "and it is the one that answers")
		assert.True(t, reply.OK)
		cancel()
		owner.Close()
	}
}

// A daemon that has bound but does not serve yet — or is too busy to answer
// in time — still owns the endpoint: silence is not a corpse while it lives.
func TestASilentLiveDaemonKeepsItsEndpoint(t *testing.T) {
	at := endpoint(t)
	owner, err := Listen(context.Background(), at)
	require.NoError(t, err)
	_, err = Listen(context.Background(), at)
	require.ErrorIs(t, err, ErrAlreadyRunning)
	_, statErr := os.Stat(at)
	require.NoError(t, statErr, "its socket was not reclaimed")

	owner.Close()
	next, err := Listen(context.Background(), at)
	require.NoError(t, err, "the lock goes with the daemon")
	next.Close()
}
