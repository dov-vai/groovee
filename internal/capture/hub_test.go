package capture

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/dov-vai/groovee/internal/screen"
)

// fakeScreen is a capture that always shows one frame and counts its closes.
// Like the real one it ends when closed, and end makes it die on its own.
type fakeScreen struct {
	frame *screen.Frame
	done  chan struct{}

	mu     sync.Mutex
	closes int
	ended  bool
}

func newFakeScreen(frame *screen.Frame) *fakeScreen {
	return &fakeScreen{frame: frame, done: make(chan struct{})}
}

func (f *fakeScreen) Latest() *screen.Frame { return f.frame }
func (f *fakeScreen) Done() <-chan struct{} { return f.done }

func (f *fakeScreen) Close() error {
	f.mu.Lock()
	f.closes++
	f.mu.Unlock()
	f.end()
	return nil
}

// end stops the capture as if its pipeline had died.
func (f *fakeScreen) end() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.ended {
		f.ended = true
		close(f.done)
	}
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
	s := newFakeScreen(&screen.Frame{W: fps})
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

// bg is the context of a caller that never gives up.
var bg = context.Background()

func noAudio(string) (Recording, error) { return nil, errors.New("no audio in this test") }

func TestScreenSharedByLeases(t *testing.T) {
	o := &screenOpener{}
	h := NewHubWith(o.open, noAudio, nil)

	a, err := h.Screen(bg, 30)
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Screen(bg, 30)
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

	slow, err := h.Screen(bg, 15)
	if err != nil {
		t.Fatal(err)
	}
	fast, err := h.Screen(bg, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got := o.fpses; len(got) != 2 || got[0] != 15 || got[1] != 30 {
		t.Fatalf("openScreen fps = %v, want [15 30]", got)
	}
	if got := slow.Latest(); got != o.opened[1].frame {
		t.Fatalf("first lease sees frame %+v, want the reopened capture's", got)
	}
	select {
	case <-slow.Done():
		t.Fatal("the reopen for a higher rate told the first lease its capture ended")
	default:
	}
	if n := o.opened[0].closeCount(); n != 1 {
		t.Fatalf("old capture closed %d times after the reopen, want 1", n)
	}

	// A lower rate shares what's open rather than reopening.
	shared, err := h.Screen(bg, 15)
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
			_, err := h.Screen(bg, 30)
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

	l, err := h.Screen(bg, 30)
	if err != nil {
		t.Fatal(err)
	}
	if len(heard) != 1 || heard[0] != "t2" {
		t.Fatalf("onToken heard %v, want [t2]", heard)
	}
	l.Release()

	l, err = h.Screen(bg, 30)
	if err != nil {
		t.Fatal(err)
	}
	l.Release()

	h.SetRestoreToken("")
	l, err = h.Screen(bg, 30)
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
	ended  bool
	done   chan struct{}
}

func newFakeRecording() *fakeRecording { return &fakeRecording{done: make(chan struct{})} }

func (r *fakeRecording) Subscribe() (<-chan []float64, func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch := make(chan []float64, 1)
	if r.ended {
		close(ch)
	} else {
		r.subs = append(r.subs, ch)
	}
	return ch, func() {}
}

func (r *fakeRecording) Done() <-chan struct{} { return r.done }

// end stops the recording as if parec had exited: every feed closes.
func (r *fakeRecording) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return
	}
	r.ended = true
	for _, ch := range r.subs {
		close(ch)
	}
	r.subs = nil
	close(r.done)
}

func (r *fakeRecording) closeCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closes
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
	rec := newFakeRecording()
	openAudio := func(source string) (Recording, error) {
		opens = append(opens, source)
		return rec, nil
	}
	h := NewHubWith((&screenOpener{}).open, openAudio, nil)
	h.SetAudioSource("mic")

	a, err := h.Audio(bg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Audio(bg)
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

	slow, err := h.Screen(bg, 15)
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
		_, err := h.Screen(bg, 30)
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
		l, err := h.Screen(bg, 15)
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

// A recording that dies on its own is dropped: the next lease opens a fresh
// one, the old leases keep their closed feed, and releasing them leaves the new
// recording alone.
func TestAudioReopensAfterTheRecordingEnds(t *testing.T) {
	var recs []*fakeRecording
	openAudio := func(string) (Recording, error) {
		r := newFakeRecording()
		recs = append(recs, r)
		return r, nil
	}
	h := NewHubWith((&screenOpener{}).open, openAudio, nil)

	old, err := h.Audio(bg)
	if err != nil {
		t.Fatal(err)
	}
	recs[0].end()
	if _, ok := <-old.Chunks(); ok {
		t.Fatal("the lease's feed stayed open after the recording ended")
	}

	fresh, err := h.Audio(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("openAudio called %d times, want 2: the ended recording was reused", len(recs))
	}
	if n := recs[0].closeCount(); n != 1 {
		t.Fatalf("ended recording closed %d times, want 1", n)
	}
	recs[1].send([]float64{0.25})
	select {
	case got, ok := <-fresh.Chunks():
		if !ok || len(got) != 1 || got[0] != 0.25 {
			t.Fatalf("new lease got %v (open %v), want [0.25]", got, ok)
		}
	case <-time.After(time.Second):
		t.Fatal("the new lease got no chunk from the fresh recording")
	}

	old.Release()
	if n := recs[1].closeCount(); n != 0 {
		t.Fatalf("releasing the old lease closed the fresh recording (%d closes)", n)
	}
	fresh.Release()
	if n := recs[1].closeCount(); n != 1 {
		t.Fatalf("fresh recording closed %d times after its last release, want 1", n)
	}
}

// A screen capture that dies on its own tells its leases through Done, and the
// next lease opens a fresh one.
func TestScreenReopensAfterTheCaptureEnds(t *testing.T) {
	o := &screenOpener{}
	h := NewHubWith(o.open, noAudio, nil)

	old, err := h.Screen(bg, 30)
	if err != nil {
		t.Fatal(err)
	}
	o.opened[0].end()
	select {
	case <-old.Done():
	case <-time.After(time.Second):
		t.Fatal("the lease never heard that its capture ended")
	}

	fresh, err := h.Screen(bg, 30)
	if err != nil {
		t.Fatal(err)
	}
	if n := o.calls(); n != 2 {
		t.Fatalf("openScreen called %d times, want 2: the ended capture was reused", n)
	}
	if got := fresh.Latest(); got != o.opened[1].frame {
		t.Fatalf("new lease sees frame %+v, want the fresh capture's", got)
	}
	select {
	case <-fresh.Done():
		t.Fatal("the new lease's capture reads as ended")
	default:
	}
	if n := o.opened[0].closeCount(); n != 1 {
		t.Fatalf("ended capture closed %d times, want 1", n)
	}

	old.Release()
	if n := o.opened[1].closeCount(); n != 0 {
		t.Fatalf("releasing the old lease closed the fresh capture (%d closes)", n)
	}
	fresh.Release()
	if n := o.opened[1].closeCount(); n != 1 {
		t.Fatalf("fresh capture closed %d times after the last release, want 1", n)
	}
}

// A caller waiting on someone else's open (the share dialog still up) gives up
// when its context does, rather than holding its stop until the dialog is
// answered. Only the caller doing the open waits on it.
func TestWaiterGivesUpWithItsContext(t *testing.T) {
	release := make(chan struct{})
	audioOpens := make(chan struct{}, 2)
	openAudio := func(string) (Recording, error) {
		audioOpens <- struct{}{}
		<-release
		return newFakeRecording(), nil
	}
	o := &screenOpener{release: release}
	h := NewHubWith(o.open, openAudio, nil)
	defer close(release)

	for _, tt := range []struct {
		name  string
		lease func(context.Context) error
		ready func() bool
	}{
		{"screen", func(ctx context.Context) error {
			_, err := h.Screen(ctx, 30)
			return err
		}, func() bool { return o.calls() > 0 }},
		{"audio", func(ctx context.Context) error {
			_, err := h.Audio(ctx)
			return err
		}, func() bool { return len(audioOpens) > 0 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			go tt.lease(bg) // the opener, blocked on the dialog
			deadline := time.Now().Add(2 * time.Second)
			for !tt.ready() {
				if time.Now().After(deadline) {
					t.Fatal("the open never started")
				}
				time.Sleep(time.Millisecond)
			}

			ctx, cancel := context.WithCancel(bg)
			waited := make(chan error, 1)
			go func() { waited <- tt.lease(ctx) }()
			time.Sleep(20 * time.Millisecond) // let it start waiting
			cancel()
			select {
			case err := <-waited:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancelled waiter got %v, want context.Canceled", err)
				}
			case <-time.After(time.Second):
				t.Fatal("the cancelled waiter is still waiting on the open")
			}
		})
	}
}
