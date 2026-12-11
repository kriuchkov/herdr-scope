// Package control is the daemon's local control channel and its instance
// lock. Whoever holds the endpoint's lock and has bound it is the daemon; a
// pid file cannot say that (a recycled pid looks alive). One JSON line per
// connection in, one JSON line back. Local only: a Unix socket owned by the
// user, or a named pipe on Windows — never a network listener.
package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/kriuchkov/herdr-scope/internal/ports"
)

// ErrAlreadyRunning means a live daemon answers the endpoint.
var ErrAlreadyRunning = errors.New("another daemon owns the control endpoint")

const (
	// defaultTimeout bounds a request; Stop waits longer, the daemon clears
	// every token before it answers.
	defaultTimeout = 1500 * time.Millisecond
	// ioTimeout bounds one connection inside the server.
	ioTimeout = 30 * time.Second
	// maxRequest is the longest request line; a longer one is a bad request.
	maxRequest = 4096
	// drain bounds how long Serve waits for answers on their way out.
	drain = 2 * time.Second
)

// Client implements ports.DaemonControl.
type Client struct {
	Endpoint string
	Timeout  time.Duration
}

// Request sends one request and reads one reply; an error means no daemon
// answered.
func (c Client) Request(ctx context.Context, request ports.ControlRequest) (ports.ControlReply, error) {
	timeout := c.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
		if request.Cmd == ports.ControlStop {
			timeout = 10 * time.Second
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := dial(ctx, c.Endpoint)
	if err != nil {
		return ports.ControlReply{}, fmt.Errorf("control: %w", err)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	line, err := json.Marshal(wireRequest(request))
	if err != nil {
		return ports.ControlReply{}, fmt.Errorf("control: %w", err)
	}
	if _, err = conn.Write(append(line, '\n')); err != nil {
		return ports.ControlReply{}, fmt.Errorf("control: %w", err)
	}
	reader := bufio.NewReaderSize(conn, 4096)
	raw, err := reader.ReadBytes('\n')
	if err != nil {
		// A peer hanging up without a word — a daemon caught mid-exit — is
		// no answer, not a hang.
		return ports.ControlReply{}, fmt.Errorf("control: %w", err)
	}
	var reply wireReply
	if err = json.Unmarshal(raw, &reply); err != nil {
		return ports.ControlReply{}, fmt.Errorf("control: %w", err)
	}
	return replyFromWire(reply), nil
}

// Server implements ports.ControlServer on a bound endpoint.
type Server struct {
	listener net.Listener
	// release drops the instance lock.
	release func()
	once    sync.Once
}

// Listen takes the endpoint's instance lock and binds it; the lock is held
// until Close. A bind that fails because the endpoint exists is settled by
// asking it: a live owner answers (ErrAlreadyRunning) — a daemon from before
// the lock, or on a file system without one — and a corpse, a stale Unix
// socket after a crash, does not and is reclaimed. Under the lock, that check
// and the reclaim are one step no second daemon can cut into.
func Listen(ctx context.Context, endpoint string) (*Server, error) {
	release, busy := hold(endpoint)
	if busy {
		return nil, ErrAlreadyRunning
	}
	listener, err := bind(ctx, endpoint)
	if err != nil {
		release()
		return nil, err
	}
	return &Server{listener: listener, release: release}, nil
}

func bind(ctx context.Context, endpoint string) (net.Listener, error) {
	listener, err := listen(endpoint)
	if err == nil {
		return listener, nil
	}
	if _, pingErr := (Client{Endpoint: endpoint}).Request(ctx, ports.ControlRequest{Cmd: ports.ControlPing}); pingErr == nil {
		return nil, ErrAlreadyRunning
	}
	if !reclaim(endpoint) {
		return nil, fmt.Errorf("control: listen %s: %w", endpoint, err)
	}
	if listener, err = listen(endpoint); err != nil {
		return nil, fmt.Errorf("control: listen %s: %w", endpoint, err)
	}
	return listener, nil
}

// Serve answers requests until ctx ends, and returns once the answers under
// way have gone out: the last of them is the reply to the stop that ended it.
func (s *Server) Serve(ctx context.Context, handler ports.ControlHandler) error {
	stop := context.AfterFunc(ctx, s.Close)
	defer stop()
	var answers sync.WaitGroup
	defer func() {
		done := make(chan struct{})
		go func() {
			answers.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(drain):
		}
	}()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("control: accept: %w", err)
		}
		answers.Go(func() { answer(ctx, conn, handler) })
	}
}

func answer(ctx context.Context, conn net.Conn, handler ports.ControlHandler) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(ioTimeout))
	// ReadSlice fails on a line that does not fit the buffer.
	reader := bufio.NewReaderSize(conn, maxRequest)
	raw, err := reader.ReadSlice('\n')
	reply := ports.ControlReply{Error: "bad_request"}
	if err == nil {
		var request wireRequest
		if json.Unmarshal(raw, &request) == nil {
			reply = handler(ctx, ports.ControlRequest(request))
		}
	}
	line, err := json.Marshal(replyToWire(reply))
	if err != nil {
		return
	}
	_, _ = conn.Write(append(line, '\n'))
}

// Close releases the endpoint, then the lock on it.
func (s *Server) Close() {
	s.once.Do(func() {
		_ = s.listener.Close()
		s.release()
	})
}

var (
	_ ports.DaemonControl = Client{}
	_ ports.ControlServer = (*Server)(nil)
)
