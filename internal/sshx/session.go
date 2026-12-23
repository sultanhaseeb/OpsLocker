package sshx

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	dialTimeout   = 15 * time.Second
	keepAlive     = 30 * time.Second
	maxBuffered   = 1 << 20 // output waiting for the screen, for each session
	pollWait      = 20 * time.Second
	clientVersion = "SSH-2.0-OpsLocker"
)

// Target says where to connect, and with what.
type Target struct {
	Host, User              string
	Port                    int
	Key, Passphrase, Secret []byte // Secret is the password
	Known                   []byte // host key that was accepted before, if any
	Accept                  string // fingerprint that the user has just accepted
	Cols, Rows              int
}

func (t Target) Addr() string { return net.JoinHostPort(t.Host, strconv.Itoa(t.Port)) }

// HostKeyError means that nothing was sent to the server, because the user has
// to decide about its identity first.
type HostKeyError struct {
	Changed     bool
	Type        string
	Fingerprint string
}

func (e *HostKeyError) Error() string {
	if e.Changed {
		return "the server's identity has changed"
	}
	return "the server is not known yet"
}

// Chunk is output for one session. Closed is set on the last one.
type Chunk struct {
	Session string `json:"session"`
	Data    []byte `json:"data"`
	Closed  bool   `json:"closed"`
	Reason  string `json:"reason"`
}

type session struct {
	id     string
	client *ssh.Client
	shell  *ssh.Session
	stdin  io.WriteCloser
	buf    []byte
	closed bool
	reason string
}

// Manager owns the open terminals.
type Manager struct {
	mu       sync.Mutex
	room     *sync.Cond // signalled when output has been collected
	sessions map[string]*session
	ready    chan struct{}
}

func NewManager() *Manager {
	m := &Manager{sessions: map[string]*session{}, ready: make(chan struct{}, 1)}
	m.room = sync.NewCond(&m.mu)
	return m
}

// dial connects and signs in. It returns the host key that was used.
func dial(ctx context.Context, t Target) (*ssh.Client, ssh.PublicKey, error) {
	var auth []ssh.AuthMethod
	if len(t.Key) > 0 {
		s, err := parse(t.Key, t.Passphrase)
		if err != nil {
			var missing *ssh.PassphraseMissingError
			if errors.As(err, &missing) {
				err = errors.New("the saved key needs a passphrase; edit the server and add it")
			}
			return nil, nil, err
		}
		auth = append(auth, ssh.PublicKeys(s))
	}
	if len(t.Secret) > 0 {
		pw := string(t.Secret)
		auth = append(auth, ssh.Password(pw), ssh.KeyboardInteractive(
			func(_, _ string, questions []string, echos []bool) ([]string, error) {
				// Answer only a single hidden question, which is the password.
				// Anything else, such as a one-time code, is not ours to guess.
				if len(questions) == 0 {
					return nil, nil
				}
				if len(questions) == 1 && !echos[0] && strings.Contains(strings.ToLower(questions[0]), "password") {
					return []string{pw}, nil
				}
				return nil, errors.New("the server asks for more than a password")
			}))
	}
	if len(auth) == 0 {
		return nil, nil, errors.New("this server has no key or password saved; edit it and add one")
	}

	var seen ssh.PublicKey
	var hostErr *HostKeyError
	cfg := &ssh.ClientConfig{
		User: t.User, Auth: auth, Timeout: dialTimeout, ClientVersion: clientVersion,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			seen = k
			if len(t.Known) > 0 && bytes.Equal(k.Marshal(), t.Known) {
				return nil
			}
			fp := ssh.FingerprintSHA256(k)
			if len(t.Known) == 0 && t.Accept != "" && t.Accept == fp {
				return nil
			}
			hostErr = &HostKeyError{Changed: len(t.Known) > 0, Type: k.Type(), Fingerprint: fp}
			return hostErr
		},
	}
	if len(t.Known) > 0 {
		// Ask for the kind of key we know, so that a server with several kinds
		// is not mistaken for a changed one.
		if k, err := ssh.ParsePublicKey(t.Known); err == nil {
			cfg.HostKeyAlgorithms = algorithms(k.Type())
		}
	}

	d := net.Dialer{Timeout: dialTimeout}
	conn, err := d.DialContext(ctx, "tcp", t.Addr())
	if err != nil {
		return nil, nil, explain(err, t)
	}
	conn.SetDeadline(time.Now().Add(dialTimeout))
	c, chans, reqs, err := ssh.NewClientConn(conn, t.Addr(), cfg)
	if err != nil {
		conn.Close()
		if hostErr != nil {
			return nil, nil, hostErr
		}
		if len(t.Known) > 0 && strings.Contains(err.Error(), "no common algorithm for host key") {
			return nil, nil, &HostKeyError{Changed: true}
		}
		return nil, nil, explain(err, t)
	}
	conn.SetDeadline(time.Time{})
	return ssh.NewClient(c, chans, reqs), seen, nil
}

func algorithms(keyType string) []string {
	if keyType == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{keyType}
}

func explain(err error, t Target) error {
	s := err.Error()
	var dns *net.DNSError
	var ne net.Error
	switch {
	case errors.As(err, &dns):
		return fmt.Errorf("could not find %s; check the address, or your VPN", t.Host)
	case strings.Contains(s, "refused"):
		return fmt.Errorf("%s refused the connection; check that SSH runs on port %d", t.Host, t.Port)
	case errors.As(err, &ne) && ne.Timeout():
		return fmt.Errorf("%s did not answer in 15 seconds; check your VPN and the firewall", t.Host)
	case strings.Contains(s, "unable to authenticate"):
		return fmt.Errorf("%s did not accept the login for %q; check the username, key and password", t.Host, t.User)
	case strings.Contains(s, "no common algorithm"):
		return fmt.Errorf("%s only offers outdated encryption that OpsLocker does not use", t.Host)
	}
	return fmt.Errorf("could not connect to %s: %w", t.Host, err)
}

// Open connects and starts a shell. The returned key is the server's.
func (m *Manager) Open(ctx context.Context, t Target) (id string, hostKey ssh.PublicKey, err error) {
	c, hk, err := dial(ctx, t)
	if err != nil {
		return "", nil, err
	}
	fail := func(what string, err error) (string, ssh.PublicKey, error) {
		c.Close()
		return "", nil, fmt.Errorf("signed in, but could not %s: %w", what, err)
	}
	sh, err := c.NewSession()
	if err != nil {
		return fail("open a session", err)
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 38400, ssh.TTY_OP_OSPEED: 38400}
	if err := sh.RequestPty("xterm-256color", max(t.Rows, 5), max(t.Cols, 20), modes); err != nil {
		return fail("open a terminal", err)
	}
	in, err := sh.StdinPipe()
	if err != nil {
		return fail("open a terminal", err)
	}
	b := make([]byte, 12)
	rand.Read(b)
	s := &session{id: hex.EncodeToString(b), client: c, shell: sh, stdin: in}
	w := writer{m, s}
	sh.Stdout, sh.Stderr = w, w
	if err := sh.Shell(); err != nil {
		return fail("start a shell", err)
	}

	m.mu.Lock()
	m.sessions[s.id] = s
	m.mu.Unlock()
	go func() {
		err := sh.Wait()
		reason := "The session ended."
		var exit *ssh.ExitError
		if err != nil && !errors.As(err, &exit) {
			reason = "The connection was lost."
		}
		m.finish(s, reason)
	}()
	go func() { // notice a dead connection, and keep NAT tables warm
		for range time.Tick(keepAlive) {
			m.mu.Lock()
			done := s.closed
			m.mu.Unlock()
			if done {
				return
			}
			reply := make(chan error, 1)
			go func() { _, _, err := c.SendRequest("keepalive@openssh.com", true, nil); reply <- err }()
			select {
			case err = <-reply:
			case <-time.After(keepAlive):
				err = errors.New("no reply")
			}
			if err != nil {
				m.finish(s, "The connection was lost.")
				return
			}
		}
	}()
	return s.id, hk, nil
}

type writer struct {
	m *Manager
	s *session
}

// Write waits while the screen is behind, which slows the server down instead
// of filling memory.
func (w writer) Write(p []byte) (int, error) {
	w.m.mu.Lock()
	defer w.m.mu.Unlock()
	for len(w.s.buf) >= maxBuffered && !w.s.closed {
		w.m.room.Wait()
	}
	if w.s.closed {
		return 0, io.ErrClosedPipe
	}
	w.s.buf = append(w.s.buf, p...)
	w.m.signal()
	return len(p), nil
}

func (m *Manager) signal() {
	select {
	case m.ready <- struct{}{}:
	default:
	}
}

func (m *Manager) finish(s *session, reason string) {
	m.mu.Lock()
	if s.closed {
		m.mu.Unlock()
		return
	}
	s.closed, s.reason = true, reason
	m.room.Broadcast()
	m.signal()
	m.mu.Unlock()
	s.client.Close()
}

// Poll returns new output from every session, and waits a while for some.
func (m *Manager) Poll(ctx context.Context) []Chunk {
	timeout := time.NewTimer(pollWait)
	defer timeout.Stop()
	for {
		m.mu.Lock()
		out := []Chunk{}
		for id, s := range m.sessions {
			if len(s.buf) == 0 && !s.closed {
				continue
			}
			out = append(out, Chunk{Session: id, Data: s.buf, Closed: s.closed, Reason: s.reason})
			s.buf = nil
			if s.closed {
				delete(m.sessions, id)
			}
		}
		m.room.Broadcast()
		m.mu.Unlock()
		if len(out) > 0 {
			return out
		}
		select {
		case <-m.ready:
		case <-timeout.C:
			return out
		case <-ctx.Done():
			return out
		}
	}
}

func (m *Manager) get(id string) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok || s.closed {
		return nil, errors.New("this session has ended")
	}
	return s, nil
}

func (m *Manager) Send(id string, data []byte) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	_, err = s.stdin.Write(data)
	return err
}

func (m *Manager) Resize(id string, cols, rows int) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	return s.shell.WindowChange(max(rows, 5), max(cols, 20))
}

func (m *Manager) Close(id string) {
	if s, err := m.get(id); err == nil {
		m.finish(s, "You closed the session.")
	}
}

func (m *Manager) CloseAll() {
	m.mu.Lock()
	all := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.mu.Unlock()
	for _, s := range all {
		m.finish(s, "OpsLocker was closed.")
	}
}
