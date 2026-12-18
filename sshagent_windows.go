//
// Copyright (c) 2014 David Mzareulyan
//
// Permission is hereby granted, free of charge, to any person obtaining a copy of this software
// and associated documentation files (the "Software"), to deal in the Software without restriction,
// including without limitation the rights to use, copy, modify, merge, publish, distribute,
// sublicense, and/or sell copies of the Software, and to permit persons to whom the Software
// is furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all copies or substantial
// portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING
// BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
// NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM,
// DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
//

//go:build windows
// +build windows

package sshagent

import (
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"

	"github.com/Microsoft/go-winio"
	"golang.org/x/crypto/ssh/agent"
)

const (
	pipe             = `\\.\pipe\`
	openSSHAgentPipe = pipe + "openssh-ssh-agent"
)

// Available returns true if Pageant is running, or if a connection can be
// made to either the agent in SSH_AUTH_SOCK or the Windows native SSH agent.
func Available() bool {
	if pageantWindow() != 0 {
		return true
	}
	conn, err := dialAgent()
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// New returns a new agent.Agent and the connection it uses. The connection
// is nil when using Pageant, otherwise the caller is responsible for closing it.
//
// Agents are tried in this order: a running pageant.exe instance (see README.md),
// the unix socket or named pipe in SSH_AUTH_SOCK, the Windows native SSH agent.
func New() (agent.Agent, net.Conn, error) {
	if pageantWindow() != 0 {
		return agent.NewClient(&conn{}), nil, nil
	}

	conn, err := dialAgent()
	if err != nil {
		return nil, nil, errors.New(
			"SSH agent requested, but could not detect Pageant or Windows native SSH agent",
		)
	}

	return agent.NewClient(conn), conn, nil
}

// dialAgent connects to the agent in SSH_AUTH_SOCK, falling back to the Windows
// native SSH agent if SSH_AUTH_SOCK is not set or not usable. The latter is common
// in Git Bash, MSYS and Cygwin shells, as their sockets are not real unix sockets.
func dialAgent() (net.Conn, error) {
	if sshAuthSock := os.Getenv("SSH_AUTH_SOCK"); sshAuthSock != "" {
		if conn, err := net.Dial("unix", sshAuthSock); err == nil {
			return conn, nil
		}

		if !strings.HasPrefix(sshAuthSock, pipe) {
			sshAuthSock = pipe + sshAuthSock
		}
		if conn, err := winio.DialPipe(sshAuthSock, nil); err == nil {
			return conn, nil
		}
	}

	return winio.DialPipe(openSSHAgentPipe, nil)
}

type conn struct {
	sync.Mutex
	buf []byte
}

func (c *conn) Close() {
	c.Lock()
	defer c.Unlock()
	c.buf = nil
}

func (c *conn) Write(p []byte) (int, error) {
	c.Lock()
	defer c.Unlock()

	resp, err := query(p)
	if err != nil {
		return 0, err
	}

	c.buf = append(c.buf, resp...)

	return len(p), nil
}

func (c *conn) Read(p []byte) (int, error) {
	c.Lock()
	defer c.Unlock()

	if len(c.buf) == 0 {
		return 0, io.EOF
	}

	n := copy(p, c.buf)
	c.buf = c.buf[n:]

	return n, nil
}
