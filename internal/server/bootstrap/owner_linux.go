package bootstrap

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// Tests link a separate executable with its own abstract socket name.
var ownerName = "@wip.server"

// The kernel releases this name on process death. It is shared across users,
// working directories and data homes within the machine's network namespace.
func acquire() (*net.UnixListener, error) {
	return net.ListenUnix("unix", &net.UnixAddr{Name: ownerName, Net: "unix"})
}

// Bind the runtime file to the live owner before contacting an HTTP endpoint.
func announce(listener *net.UnixListener, fingerprint string) {
	for {
		conn, err := listener.AcceptUnix()
		if err != nil {
			return
		}
		conn.SetWriteDeadline(time.Now().Add(time.Second))
		io.WriteString(conn, fingerprint)
		conn.Close()
	}
}

type ownerInfo struct {
	fingerprint string
	pid         int
}

func probe(ctx context.Context, waitingFor int) (ownerInfo, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", ownerName)
	if errors.Is(err, unix.ECONNREFUSED) {
		return ownerInfo{}, nil
	}
	if err != nil {
		return ownerInfo{}, err
	}
	defer conn.Close()
	raw, err := conn.(*net.UnixConn).SyscallConn()
	if err != nil {
		return ownerInfo{}, err
	}
	var peer *unix.Ucred
	var peerErr error
	if err := raw.Control(func(fd uintptr) {
		peer, peerErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return ownerInfo{}, err
	}
	if peerErr != nil {
		return ownerInfo{}, peerErr
	}
	if waitingFor != 0 && int(peer.Pid) != waitingFor {
		return ownerInfo{pid: int(peer.Pid)}, nil
	}
	if peer.Uid != uint32(os.Geteuid()) {
		return ownerInfo{}, errors.New("server belongs to another user or cannot be verified")
	}
	deadline, _ := ctx.Deadline()
	conn.SetReadDeadline(deadline)
	data, err := io.ReadAll(io.LimitReader(conn, 65))
	if err != nil || len(data) != 64 {
		return ownerInfo{}, errors.New("server ownership could not be verified")
	}
	return ownerInfo{fingerprint: string(data), pid: int(peer.Pid)}, nil
}

// A pidfd stays bound to the original process even if a replacement binds
// the socket or the numeric PID is reused during shutdown.
func waitForExit(ctx context.Context, fd int) error {
	deadline, _ := ctx.Deadline()
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return errors.New("server shutdown timed out")
		}
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, int(remaining.Round(time.Millisecond).Milliseconds()))
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		if n == 1 && fds[0].Revents&unix.POLLIN != 0 {
			return nil
		}
		return errors.New("server shutdown timed out")
	}
}

// Older kernels and restricted environments may lack pidfds. Check the peer
// before reading its announcement so a new owner cannot delay this stop.
func waitForRelease(ctx context.Context, original ownerInfo) error {
	for {
		next, err := probe(ctx, original.pid)
		if err == nil && next != original {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("server shutdown timed out")
		case <-time.After(25 * time.Millisecond):
		}
	}
}
