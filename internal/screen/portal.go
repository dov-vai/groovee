// Package screen captures the desktop on Wayland via the XDG Desktop Portal
// ScreenCast interface and turns monitor edges into per-segment colors.
//
// On Wayland there is no direct framebuffer grab: an app asks the portal for a
// ScreenCast session, the compositor shows a picker, and hands back a PipeWire
// node. We open that node with GStreamer (see capture.go) rather than binding
// libpipewire directly.
package screen

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/godbus/dbus/v5"
)

// ErrDeclined reports that the user dismissed the portal's screen-share dialog.
// Callers that retry on failure should not retry this one: the answer was no,
// and asking again just puts the dialog back up.
var ErrDeclined = errors.New("screen share declined")

const (
	portalBus  = "org.freedesktop.portal.Desktop"
	portalPath = "/org/freedesktop/portal/desktop"
	scIface    = "org.freedesktop.portal.ScreenCast"
	reqIface   = "org.freedesktop.portal.Request"
	sessIface  = "org.freedesktop.portal.Session"
)

// Source-type and cursor-mode bit values from the ScreenCast spec.
const (
	sourceMonitor = uint32(1)
	cursorHidden  = uint32(1)
)

// persistExplicit asks the portal to remember this share until the user
// explicitly revokes it, which is what makes a restore token outlive a reboot.
// Requires ScreenCast interface version 4; older portals ignore the token.
const persistExplicit = uint32(2)

// Session is an open portal ScreenCast session bound to one PipeWire node.
type Session struct {
	conn    *dbus.Conn
	signals chan *dbus.Signal
	session dbus.ObjectPath

	NodeID uint32 // PipeWire node to capture
	FD     int    // PipeWire remote fd (owned; released by Close)

	// RestoreToken, when non-empty, restores this exact share on a later Open
	// without showing the picker. The portal issues a fresh token on every
	// successful Start, so callers must persist the newest one, not the one
	// they passed in.
	RestoreToken string
}

var tokenSeq uint64

func nextToken(prefix string) string {
	return fmt.Sprintf("govsync_%s_%d", prefix, atomic.AddUint64(&tokenSeq, 1))
}

// Open negotiates a monitor ScreenCast session.
//
// With an empty restoreToken it blocks while the compositor shows its
// screen-picker dialog and the user approves the share. With a token from a
// previous session the compositor restores that monitor silently — this is what
// lets the daemon restart video sync (after a config change, a lock, or a
// reboot) without prompting. A stale or rejected token is not an error: the
// portal just falls back to showing the picker.
//
// The chosen PipeWire node, remote fd, and a freshly issued RestoreToken are
// stored on the returned Session.
func Open(restoreToken string) (*Session, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("connect session bus: %w", err)
	}

	// One broad match for all portal Request responses, added before any call
	// so we never race a fast reply. Each call is correlated by its handle.
	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface(reqIface),
		dbus.WithMatchMember("Response"),
	); err != nil {
		conn.Close()
		return nil, fmt.Errorf("add match: %w", err)
	}
	s := &Session{conn: conn, FD: -1, signals: make(chan *dbus.Signal, 16)}
	conn.Signal(s.signals)

	if err := s.createSession(); err != nil {
		conn.Close()
		return nil, err
	}
	if err := s.selectMonitor(restoreToken); err != nil {
		s.Close()
		return nil, err
	}
	if err := s.start(); err != nil {
		s.Close()
		return nil, err
	}
	if err := s.openPipeWire(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Session) portal() dbus.BusObject {
	return s.conn.Object(portalBus, portalPath)
}

// call invokes a portal method that returns a Request handle and blocks until
// the matching Response signal arrives, returning its results dict.
func (s *Session) call(method string, args ...interface{}) (map[string]dbus.Variant, error) {
	var handle dbus.ObjectPath
	if err := s.portal().Call(method, 0, args...).Store(&handle); err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	for sig := range s.signals {
		if sig.Path != handle || sig.Name != reqIface+".Response" {
			continue
		}
		var code uint32
		var results map[string]dbus.Variant
		if err := dbus.Store(sig.Body, &code, &results); err != nil {
			return nil, fmt.Errorf("%s response: %w", method, err)
		}
		// Response 1 is the spec's "user cancelled the interaction"; 2 is a
		// failure the user didn't choose.
		if code == 1 {
			return nil, fmt.Errorf("%s: %w", method, ErrDeclined)
		}
		if code != 0 {
			return nil, fmt.Errorf("%s failed (response %d)", method, code)
		}
		return results, nil
	}
	return nil, fmt.Errorf("%s: signal channel closed", method)
}

func (s *Session) createSession() error {
	opts := map[string]dbus.Variant{
		"handle_token":         dbus.MakeVariant(nextToken("req")),
		"session_handle_token": dbus.MakeVariant(nextToken("sess")),
	}
	res, err := s.call(scIface+".CreateSession", opts)
	if err != nil {
		return err
	}
	v, ok := res["session_handle"]
	if !ok {
		return fmt.Errorf("CreateSession: no session_handle in response")
	}
	s.session = dbus.ObjectPath(v.Value().(string))
	return nil
}

func (s *Session) selectMonitor(restoreToken string) error {
	opts := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(nextToken("req")),
		"types":        dbus.MakeVariant(sourceMonitor),
		"multiple":     dbus.MakeVariant(false),
		"cursor_mode":  dbus.MakeVariant(cursorHidden),
		"persist_mode": dbus.MakeVariant(persistExplicit),
	}
	if restoreToken != "" {
		opts["restore_token"] = dbus.MakeVariant(restoreToken)
	}
	_, err := s.call(scIface+".SelectSources", s.session, opts)
	return err
}

// pwStream matches one element of the Start response's a(ua{sv}) "streams".
type pwStream struct {
	NodeID uint32
	Props  map[string]dbus.Variant
}

func (s *Session) start() error {
	opts := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(nextToken("req")),
	}
	// Empty parent-window token: the picker is a standalone dialog.
	res, err := s.call(scIface+".Start", s.session, "", opts)
	if err != nil {
		return err
	}
	v, ok := res["streams"]
	if !ok {
		return fmt.Errorf("Start: no streams in response")
	}
	var streams []pwStream
	if err := v.Store(&streams); err != nil {
		return fmt.Errorf("Start: decode streams: %w", err)
	}
	if len(streams) == 0 {
		return fmt.Errorf("Start: no monitor selected")
	}
	s.NodeID = streams[0].NodeID

	// Present only when the portal honored persist_mode. Absent (older portal,
	// or the user declined to persist) just means the next Open shows the picker.
	if v, ok := res["restore_token"]; ok {
		if tok, ok := v.Value().(string); ok {
			s.RestoreToken = tok
		}
	}
	return nil
}

func (s *Session) openPipeWire() error {
	var fd dbus.UnixFD
	err := s.portal().Call(scIface+".OpenPipeWireRemote", 0, s.session,
		map[string]dbus.Variant{}).Store(&fd)
	if err != nil {
		return fmt.Errorf("OpenPipeWireRemote: %w", err)
	}
	s.FD = int(fd)
	return nil
}

// Close ends the session and releases the PipeWire fd and bus connection.
func (s *Session) Close() error {
	if s.session != "" {
		s.conn.Object(portalBus, s.session).Call(sessIface+".Close", 0)
		s.session = ""
	}
	if s.FD >= 0 {
		closeFD(s.FD)
		s.FD = -1
	}
	return s.conn.Close()
}
