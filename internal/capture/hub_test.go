package capture

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/screen"
)

// fakeScreen is a capture that always shows one frame and counts its closes.
type fakeScreen struct {
	frame *screen.Frame

	mu     sync.Mutex
	closes int
}

func (f *fakeScreen) Latest() *screen.Frame { return f.frame }

func (f *fakeScreen) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closes++
	return nil
}

func (f *fakeScreen) closeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closes
}

// screenOpener records every open and hands out a fresh fakeScreen each time.
type screenOpener struct {
	mu      sync.Mutex
	tokens  []string
	fpses   []int
	opened  []*fakeScreen
	issue   string        // the token each open reports
	err     error         // returned instead of a capture when set
	release chan struct{} // when set, opens block until it closes
}

func (o *screenOpener) open(token string, fps int) (ScreenCapture, string, error) {
	o.mu.Lock()
	o.tokens = append(o.tokens, token)
	o.fpses = append(o.fpses, fps)
	release, err, issue := o.release, o.err, o.issue
	o.mu.Unlock()

	if release != nil {
		<-release
	}
	if err != nil {
		return nil, "", err
	}
	s := &fakeScreen{frame: &screen.Frame{W: fps}}
	o.mu.Lock()
	o.opened = append(o.opened, s)
	o.mu.Unlock()
	return s, issue, nil
}

func (o *screenOpener) calls() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.fpses)
}

func noAudio(string) (Recording, error) { return nil, errors.New("no audio in this test") }

func TestScreenSharedByLeases(t *testing.T) {
	o := &screenOpener{}
	h := NewHubWith(o.open, noAudio, nil)

	a, err := h.Screen(30)
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Screen(30)
	if err != nil {
		t.Fatal(err)
	}
	if n := o.calls(); n != 1 {
		t.Fatalf("openScreen called %d times, want 1", n)
	}

	a.Release()
	a.Release() // a second release of the same lease must not count again
	if n := o.opened[0].closeCount(); n != 0 {
		t.Fatalf("capture closed %d times with a lease still held, want 0", n)
	}
	if b.Latest() == nil {
		t.Fatal("the remaining lease lost its frames")
	}

	b.Release()
	if n := o.opened[0].closeCount(); n != 1 {
		t.Fatalf("capture closed %d times after the last release, want 1", n)
	}
}

func TestScreenReopensForHigherFPS(t *testing.T) {
	o := &screenOpener{}
	h := NewHubWith(o.open, noAudio, nil)

	slow, err := h.Screen(15)
	if err != nil {
		t.Fatal(err)
	}
	fast, err := h.Screen(30)
	if err != nil {
		t.Fatal(err)
	}
	if got := o.fpses; len(got) != 2 || got[0] != 15 || got[1] != 30 {
		t.Fatalf("openScreen fps = %v, want [15 30]", got)
	}
	if got := slow.Latest(); got != o.opened[1].frame {
		t.Fatalf("first lease sees frame %+v, want the reopened capture's", got)
	}
	if n := o.opened[0].closeCount(); n != 1 {
		t.Fatalf("old capture closed %d times after the reopen, want 1", n)
	}

	// A lower rate shares what's open rather than reopening.
	shared, err := h.Screen(15)
	if err != nil {
		t.Fatal(err)
	}
	if n := o.calls(); n != 2 {
		t.Fatalf("openScreen called %d times, want 2", n)
	}
	shared.Release()
	slow.Release()
	fast.Release()
	if n := o.opened[1].closeCount(); n != 1 {
		t.Fatalf("reopened capture closed %d times after the last release, want 1", n)
	}
}

func TestScreenDeclinedReachesEveryWaiter(t *testing.T) {
	o := &screenOpener{err: screen.ErrDeclined, release: make(chan struct{})}
	h := NewHubWith(o.open, noAudio, nil)

	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := h.Screen(30)
			errs <- err
		}()
	}
	// Let both callers reach the hub before the dialog is answered.
	deadline := time.Now().Add(2 * time.Second)
	for o.calls() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(o.release)

	for range 2 {
		if err := <-errs; !errors.Is(err, screen.ErrDeclined) {
			t.Fatalf("Screen error = %v, want ErrDeclined", err)
		}
	}
	if n := o.calls(); n != 1 {
		t.Fatalf("openScreen called %d times, want 1", n)
	}
}

func TestScreenReportsToken(t *testing.T) {
	o := &screenOpener{issue: "t2"}
	var heard []string
	h := NewHubWith(o.open, noAudio, func(tok string) { heard = append(heard, tok) })
	h.SetRestoreToken("t1")

	l, err := h.Screen(30)
	if err != nil {
		t.Fatal(err)
	}
	if len(heard) != 1 || heard[0] != "t2" {
		t.Fatalf("onToken heard %v, want [t2]", heard)
	}
	l.Release()

	l, err = h.Screen(30)
	if err != nil {
		t.Fatal(err)
	}
	l.Release()

	h.SetRestoreToken("")
	l, err = h.Screen(30)
	if err != nil {
		t.Fatal(err)
	}
	l.Release()

	if got := o.tokens; len(got) != 3 || got[0] != "t1" || got[1] != "t2" || got[2] != "" {
		t.Fatalf("openScreen tokens = %q, want [t1 t2 \"\"]", got)
	}
}

// fakeRecording fans chunks out to its subscribers like audio.Recorder.
type fakeRecording struct {
	mu     sync.Mutex
	subs   []chan []float64
	closes int
}

func (r *fakeRecording) Subscribe() (<-chan []float64, func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch := make(chan []float64, 1)
	r.subs = append(r.subs, ch)
	return ch, func() {}
}

func (r *fakeRecording) send(chunk []float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ch := range r.subs {
		ch <- chunk
	}
}

func (r *fakeRecording) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closes++
	return nil
}

func TestAudioSharedAndClosedOnLastRelease(t *testing.T) {
	var opens []string
	rec := &fakeRecording{}
	openAudio := func(source string) (Recording, error) {
		opens = append(opens, source)
		return rec, nil
	}
	h := NewHubWith((&screenOpener{}).open, openAudio, nil)
	h.SetAudioSource("mic")

	a, err := h.Audio()
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Audio()
	if err != nil {
		t.Fatal(err)
	}
	if len(opens) != 1 || opens[0] != "mic" {
		t.Fatalf("openAudio calls = %q, want [mic]", opens)
	}

	rec.send([]float64{0.5})
	for name, l := range map[string]*AudioLease{"a": a, "b": b} {
		select {
		case got := <-l.Chunks():
			if len(got) != 1 || got[0] != 0.5 {
				t.Fatalf("lease %s got %v, want [0.5]", name, got)
			}
		case <-time.After(time.Second):
			t.Fatalf("lease %s got no chunk", name)
		}
	}

	a.Release()
	if rec.closes != 0 {
		t.Fatalf("recording closed %d times with a lease still held, want 0", rec.closes)
	}
	b.Release()
	if rec.closes != 1 {
		t.Fatalf("recording closed %d times after the last release, want 1", rec.closes)
	}
}

func TestScreenLowerFPSSharesDuringFailedReopen(t *testing.T) {
	o := &screenOpener{}
	h := NewHubWith(o.open, noAudio, nil)

	slow, err := h.Screen(15)
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Release()

	// The reopen for 30fps blocks on the dialog and will be declined.
	o.mu.Lock()
	o.err, o.release = screen.ErrDeclined, make(chan struct{})
	o.mu.Unlock()
	fastErr := make(chan error, 1)
	go func() {
		_, err := h.Screen(30)
		fastErr <- err
	}()
	deadline := time.Now().Add(2 * time.Second)
	for o.calls() < 2 {
		if time.Now().After(deadline) {
			t.Fatal("the 30fps reopen never reached the opener")
		}
		time.Sleep(time.Millisecond)
	}

	// The 15fps capture already fits, so this must not wait on the reopen.
	type result struct {
		lease *ScreenLease
		err   error
	}
	shared := make(chan result, 1)
	go func() {
		l, err := h.Screen(15)
		shared <- result{l, err}
	}()
	var r result
	select {
	case r = <-shared:
	case <-time.After(2 * time.Second):
		close(o.release)
		t.Fatal("Screen(15) waited on the in-flight reopen instead of sharing")
	}
	close(o.release)

	if err := <-fastErr; !errors.Is(err, screen.ErrDeclined) {
		t.Fatalf("Screen(30) error = %v, want ErrDeclined", err)
	}
	if r.err != nil {
		t.Fatalf("Screen(15) error = %v, want it to share the open capture", r.err)
	}
	defer r.lease.Release()
	if got := r.lease.Latest(); got != o.opened[0].frame {
		t.Fatalf("shared lease sees frame %+v, want the 15fps capture's", got)
	}
}
