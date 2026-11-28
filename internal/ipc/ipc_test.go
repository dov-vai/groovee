package ipc

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func receive(t *testing.T, c <-chan Message) Message {
	t.Helper()
	select {
	case m, ok := <-c:
		if !ok {
			t.Fatal("channel closed")
		}
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("nothing received")
	}
	return Message{}
}

// Requests reach the server's handler; broadcasts reach every client.
func TestRequestsAndBroadcasts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.sock")
	requests := make(chan Message, 4)
	srv, err := Listen(path, func(m Message) { requests <- m })
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	a, err := Dial(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Dial(path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	want := Message{Type: TypeBlink, Segments: []int{10, 11}}
	if err := a.Send(want); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, requests); !reflect.DeepEqual(got, want) {
		t.Errorf("server got %+v, want %+v", got, want)
	}

	// Both clients must be registered before the broadcast; give the accept
	// loop a moment.
	time.Sleep(100 * time.Millisecond)
	srv.Broadcast(Message{Type: TypeBrightness, Brightness: 42})
	for name, c := range map[string]*Client{"a": a, "b": b} {
		if got := receive(t, c.Messages()); got.Type != TypeBrightness || got.Brightness != 42 {
			t.Errorf("client %s got %+v, want brightness 42", name, got)
		}
	}
}

// A client that goes away is dropped, and broadcasts keep reaching the rest.
func TestClosedClientIsDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.sock")
	srv, err := Listen(path, func(Message) {})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	gone, _ := Dial(path)
	stays, err := Dial(path)
	if err != nil {
		t.Fatal(err)
	}
	defer stays.Close()
	time.Sleep(100 * time.Millisecond)
	gone.Close()

	srv.Broadcast(Message{Type: TypeBrightness, Brightness: 7})
	if got := receive(t, stays.Messages()); got.Brightness != 7 {
		t.Errorf("remaining client got %+v", got)
	}
}

// The client's channel closes when the server goes away, so the GUI knows to
// reconnect.
func TestClientSeesServerClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.sock")
	srv, err := Listen(path, func(Message) {})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Dial(path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	time.Sleep(100 * time.Millisecond)
	srv.Close()
	select {
	case _, ok := <-c.Messages():
		if ok {
			t.Error("got a message, want the channel closed")
		}
	case <-time.After(2 * time.Second):
		t.Error("client's channel didn't close after the server closed")
	}
}

// A socket file left by a crashed daemon is replaced; a live one is refused.
func TestListenReplacesStaleSocketOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.sock")
	first, err := Listen(path, func(Message) {})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(path, func(Message) {}); err == nil {
		t.Error("a second Listen on a live socket succeeded, want an error")
	}
	first.Close()

	// Simulate a crash: the file stays behind but nothing listens. (A clean
	// Close removes it, so put one back by hand.)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := Listen(path, func(Message) {})
	if err != nil {
		t.Fatalf("Listen over a stale socket: %v", err)
	}
	second.Close()
}

// Every message names the device it is about, so a window can tell which of
// several devices a change belongs to.
func TestMessageCarriesIP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.sock")
	srv, err := Listen(path, func(Message) {})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	c, err := Dial(path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	time.Sleep(100 * time.Millisecond)

	srv.Broadcast(Message{Type: TypePower, IP: "192.168.1.247", On: true})
	if got := receive(t, c.Messages()); got.IP != "192.168.1.247" || got.Type != TypePower || !got.On {
		t.Errorf("client got %+v, want power on for 192.168.1.247", got)
	}
}
