// Package ipc is the local channel between the daemon and an open GUI window,
// for things that happen now rather than settings (those stay in the config
// file): the device's brightness changing, and asking the running stream to
// blink a piece.
//
// It's a Unix socket carrying one JSON Message per line. The daemon listens;
// a GUI window connects while it's open and reconnects if the daemon restarts.
// Neither depends on the other: without a daemon the GUI talks to the device
// directly, and the daemon never needs a window.
package ipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
)

// Message types.
const (
	// TypeBrightness: from a GUI, set one device's brightness; from the
	// daemon, that device's brightness has changed (whoever changed it).
	TypeBrightness = "brightness"
	// TypeBlink: from a GUI, flash these segments of one device so the person
	// can see which physical piece they are. With no segments, the whole
	// device flashes.
	TypeBlink = "blink"
	// TypePower: from a GUI, switch one device on or off; from the daemon, that
	// device was switched on or off.
	TypePower = "power"
)

// Message is one line on the channel.
type Message struct {
	Type       string `json:"type"`
	IP         string `json:"ip,omitempty"`         // the device this is about, for every type
	Brightness int    `json:"brightness,omitempty"` // 1-100, TypeBrightness
	Segments   []int  `json:"segments,omitempty"`   // TypeBlink
	On         bool   `json:"on,omitempty"`         // TypePower
}

// Path is where the daemon's socket lives: in the user's runtime directory,
// which only they can reach, or a per-user temp directory without one.
func Path() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = filepath.Join(os.TempDir(), fmt.Sprintf("groovee-%d", os.Getuid()))
	}
	return filepath.Join(dir, "groovee", "daemon.sock")
}

// Server is the daemon's end: it hands each incoming Message to a handler and
// can broadcast to every connected window.
type Server struct {
	ln     net.Listener
	handle func(Message)

	mu      sync.Mutex
	clients map[net.Conn]*json.Encoder
	closed  bool
}

// Listen starts serving at path. A socket file left by a daemon that crashed is
// replaced, but if another daemon is still listening there, Listen fails rather
// than steal its socket. handle runs on the connection's goroutine.
func Listen(path string, handle func(Message)) (*Server, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if c, err := net.Dial("unix", path); err == nil {
		c.Close()
		return nil, fmt.Errorf("%s: another daemon is already listening", path)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	s := &Server{ln: ln, handle: handle, clients: make(map[net.Conn]*json.Encoder)}
	go s.accept()
	return s, nil
}

func (s *Server) accept() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return // closed
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			conn.Close()
			return
		}
		s.clients[conn] = json.NewEncoder(conn)
		s.mu.Unlock()
		go s.serve(conn)
	}
}

// serve reads one connection's messages until it closes.
func (s *Server) serve(conn net.Conn) {
	defer s.drop(conn)
	sc := bufio.NewScanner(conn)
	for sc.Scan() {
		var m Message
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			continue // not ours, or garbled: ignore the line
		}
		s.handle(m)
	}
}

func (s *Server) drop(conn net.Conn) {
	s.mu.Lock()
	delete(s.clients, conn)
	s.mu.Unlock()
	conn.Close()
}

// Broadcast sends m to every connected window. A window that can't take it is
// dropped; it reconnects if it's still there.
func (s *Server) Broadcast(m Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for conn, enc := range s.clients {
		if err := enc.Encode(m); err != nil {
			delete(s.clients, conn)
			conn.Close()
		}
	}
}

// Close stops serving, disconnects every window and removes the socket file.
func (s *Server) Close() error {
	s.mu.Lock()
	s.closed = true
	for conn := range s.clients {
		conn.Close()
	}
	s.clients = nil
	s.mu.Unlock()
	return s.ln.Close()
}

// Client is a GUI window's end of the channel.
type Client struct {
	conn net.Conn
	enc  *json.Encoder
	mu   sync.Mutex // serializes Send
	msgs chan Message
}

// Dial connects to the daemon at path. It fails when no daemon is running.
func Dial(path string) (*Client, error) {
	conn, err := net.Dial("unix", path)
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, enc: json.NewEncoder(conn), msgs: make(chan Message, 16)}
	go c.read()
	return c, nil
}

func (c *Client) read() {
	defer close(c.msgs)
	sc := bufio.NewScanner(c.conn)
	for sc.Scan() {
		var m Message
		if err := json.Unmarshal(sc.Bytes(), &m); err == nil {
			c.msgs <- m
		}
	}
}

// Messages delivers what the daemon broadcasts. It's closed when the
// connection ends (the daemon stopped, or Close was called).
func (c *Client) Messages() <-chan Message { return c.msgs }

// Send sends m to the daemon.
func (c *Client) Send(m Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.enc.Encode(m)
}

// Close disconnects.
func (c *Client) Close() error { return c.conn.Close() }
