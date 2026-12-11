//go:build linux

package easyrsa

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// Serve listens on the helper socket until ctx ends. Only the panel's own user (checked by
// the kernel via SO_PEERCRED) may talk to it, and each connection carries one request.
func (h *Helper) Serve(ctx context.Context) error {
	path := h.Cfg.SocketPath
	if path == "" {
		return errors.New("no socket path configured")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	os.Remove(path)
	old := unix.Umask(0o117) // socket created 0660
	ln, err := net.Listen("unix", path)
	unix.Umask(old)
	if err != nil {
		return err
	}
	defer ln.Close()
	go func() { <-ctx.Done(); ln.Close() }()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go h.serveConn(ctx, conn.(*net.UnixConn))
	}
}

func (h *Helper) serveConn(ctx context.Context, conn *net.UnixConn) {
	defer conn.Close()
	if h.Cfg.PanelUID >= 0 {
		uid, err := peerUID(conn)
		if err != nil || uid != h.Cfg.PanelUID {
			writeResp(conn, Response{Error: "not allowed"})
			return
		}
	}
	conn.SetDeadline(time.Now().Add(4 * time.Minute))
	line, err := bufio.NewReaderSize(io.LimitReader(conn, 8192), 8192).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return
	}
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		writeResp(conn, Response{Error: "bad request"})
		return
	}
	resp := h.Handle(ctx, req)
	fmt.Fprintf(os.Stderr, "pki-helper: action=%s cn=%q ok=%v err=%q\n", req.Action, req.CN, resp.OK, resp.Error)
	writeResp(conn, resp)
}

func writeResp(conn net.Conn, r Response) {
	b, _ := json.Marshal(r)
	conn.Write(append(b, '\n'))
}

func peerUID(conn *net.UnixConn) (int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return -1, err
	}
	uid := -1
	var gerr error
	if err := raw.Control(func(fd uintptr) {
		cred, e := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if e != nil {
			gerr = e
			return
		}
		uid = int(cred.Uid)
	}); err != nil {
		return -1, err
	}
	return uid, gerr
}
