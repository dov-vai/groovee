// Package capture owns the screen cast and the audio recording that every
// device's pipeline shares, so driving several lights still costs one capture
// of each. Pipelines borrow them through leases; the capture opens with the
// first lease and stops with the last release.
package capture

import (
	"context"
	"errors"
	"sync"

	"github.com/dov-vai/groovee/internal/audio"
	"github.com/dov-vai/groovee/internal/screen"
)

// ErrClosed is returned for a lease asked of a hub that has been closed.
var ErrClosed = errors.New("capture hub closed")

// ScreenCapture is an open screen cast. Done closes once it has stopped
// capturing, whether closed or dead on its own (the pipeline exited).
type ScreenCapture interface {
	screen.Frames
	Done() <-chan struct{}
	Close() error
}

// Recording is an open audio recording that any number of readers subscribe to.
// Done closes once it has stopped recording, whether closed or dead on its own
// (parec exited).
type Recording interface {
	Subscribe() (<-chan []float64, func())
	Done() <-chan struct{}
	Close() error
}

// Hub hands out leases on the shared captures. It is safe for concurrent use.
type Hub struct {
	openScreen func(token string, fps int) (ScreenCapture, string, error)
	openAudio  func(source string) (Recording, error)
	onToken    func(string)

	mu     sync.Mutex
	closed bool
	token  string // restore token for the next screen open
	source string // audio source for the next recording

	screen      ScreenCapture
	screenFPS   int
	screenUsers int
	screenOpen  *opening // the screen open in flight, if any
	// screenLost closes when the capture the leases read dies on its own, so
	// their pipelines fail and come back onto a fresh one. It outlives a reopen
	// at a higher rate, which the leases ride through. Set whenever screen is.
	screenLost chan struct{}

	audio      Recording
	audioUsers int
	audioOpen  *opening // the audio open in flight, if any
}

// opening lets callers that arrive during an open wait for it instead of
// starting another, which for the screen would be a second portal dialog.
type opening struct {
	done chan struct{}
	err  error // set before done closes
}

// wait waits for the open to finish and returns its error, or ctx's if ctx
// ends first.
func (op *opening) wait(ctx context.Context) error {
	select {
	case <-op.done:
		return op.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// NewHub returns a hub over the real screen portal and parec. onToken, if not
// nil, hears each restore token the portal issues.
func NewHub(onToken func(string)) *Hub {
	return NewHubWith(openScreen, openAudio, onToken)
}

// NewHubWith returns a hub over the given openers, so tests can stand in fakes.
// openScreen returns the capture and the restore token the portal issued for it.
func NewHubWith(
	openScreen func(token string, fps int) (ScreenCapture, string, error),
	openAudio func(source string) (Recording, error),
	onToken func(string),
) *Hub {
	return &Hub{openScreen: openScreen, openAudio: openAudio, onToken: onToken}
}

// SetRestoreToken sets the token the next screen open restores the share with;
// "" asks the user to pick a monitor again. An open capture is unaffected.
func (h *Hub) SetRestoreToken(token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.token = token
}

// SetAudioSource sets the source the next recording reads ("" = the default
// sink's monitor). An open recording is unaffected.
func (h *Hub) SetAudioSource(source string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.source = source
}

// ScreenLease is one user's hold on the shared screen cast.
type ScreenLease struct {
	hub     *Hub
	lost    <-chan struct{}
	release sync.Once
}

// Screen leases the screen cast, captured at least fps frames a second. A rate
// above the open capture's reopens it at that rate with the current token, which
// restores the share without a dialog; a lower one shares what is open.
//
// A caller arriving while another's open is in flight waits for its result,
// giving up with ctx.Err() if ctx ends first. The caller doing the open waits
// on the portal, ctx or not: the dialog can't be withdrawn.
func (h *Hub) Screen(ctx context.Context, fps int) (*ScreenLease, error) {
	h.mu.Lock()
	for {
		if h.closed {
			h.mu.Unlock()
			return nil, ErrClosed
		}
		if dead := h.dropEndedScreen(); dead != nil {
			h.mu.Unlock()
			dead.Close()
			h.mu.Lock()
			continue
		}
		// A capture that is fast enough is shared even while a reopen for a
		// higher rate is in flight, so that reopen failing can't fail this caller.
		if h.screen != nil && h.screenFPS >= fps {
			h.screenUsers++
			lease := &ScreenLease{hub: h, lost: h.screenLost}
			h.mu.Unlock()
			return lease, nil
		}
		if op := h.screenOpen; op != nil {
			h.mu.Unlock()
			if err := op.wait(ctx); err != nil {
				return nil, err
			}
			h.mu.Lock()
			continue // it may have opened below the rate this caller wants
		}
		break
	}

	// The open runs unlocked: the portal may wait on the user's answer.
	op := &opening{done: make(chan struct{})}
	h.screenOpen = op
	token := h.token
	h.mu.Unlock()

	capture, issued, err := h.openScreen(token, fps)

	h.mu.Lock()
	h.screenOpen = nil
	if err == nil && h.closed {
		capture.Close()
		err = ErrClosed
	}
	op.err = err
	close(op.done)
	if err != nil {
		h.mu.Unlock()
		return nil, err
	}
	if issued != "" {
		h.token = issued // a restore token is good for one use; the next open needs this one
	}
	// Leases read through the hub, so swapping the capture moves them all onto
	// the new one; the old one stops only after nobody can reach it.
	old := h.screen
	h.screen, h.screenFPS = capture, fps
	if h.screenLost == nil {
		h.screenLost = make(chan struct{})
	}
	h.screenUsers++
	lease := &ScreenLease{hub: h, lost: h.screenLost}
	h.mu.Unlock()

	go h.watchScreen(capture)
	if old != nil {
		old.Close()
	}
	if issued != "" && h.onToken != nil {
		h.onToken(issued)
	}
	return lease, nil
}

// watchScreen drops c once it ends, if it ended on its own while still the
// capture the leases read, so they hear of it without asking.
func (h *Hub) watchScreen(c ScreenCapture) {
	<-c.Done()
	h.mu.Lock()
	var dead ScreenCapture
	if h.screen == c {
		dead = h.dropEndedScreen()
	}
	h.mu.Unlock()
	if dead != nil {
		dead.Close()
	}
}

// dropEndedScreen forgets the screen capture if it has ended on its own and
// tells its leases, so the next lease opens a fresh one. It returns the dead
// capture for the caller to close once unlocked. h.mu must be held.
func (h *Hub) dropEndedScreen() ScreenCapture {
	if h.screen == nil {
		return nil
	}
	select {
	case <-h.screen.Done():
	default:
		return nil
	}
	dead := h.screen
	h.screen, h.screenFPS = nil, 0
	close(h.screenLost)
	h.screenLost = nil
	return dead
}

// Latest returns the newest frame of the shared capture, or nil before the
// first one arrives.
func (l *ScreenLease) Latest() *screen.Frame {
	l.hub.mu.Lock()
	capture := l.hub.screen
	l.hub.mu.Unlock()
	if capture == nil {
		return nil
	}
	return capture.Latest()
}

// Done closes when the capture this lease reads has died on its own; a reopen
// at a higher rate doesn't count. The lease reads nothing more, so its user
// releases it and takes a new one.
func (l *ScreenLease) Done() <-chan struct{} { return l.lost }

// Release gives the lease back; the last one stops the capture. Releasing a
// lease again does nothing.
func (l *ScreenLease) Release() {
	l.release.Do(func() {
		h := l.hub
		h.mu.Lock()
		h.screenUsers--
		var last ScreenCapture
		if h.screenUsers == 0 {
			last = h.screen
			h.screen, h.screenFPS, h.screenLost = nil, 0, nil
		}
		h.mu.Unlock()
		if last != nil {
			last.Close()
		}
	})
}

// AudioLease is one user's subscription to the shared recording.
type AudioLease struct {
	hub     *Hub
	rec     Recording // the recording subscribed to
	chunks  <-chan []float64
	cancel  func()
	release sync.Once
}

// Audio leases the shared recording of the current source. Like Screen, a
// caller waiting on another's open gives up when ctx ends.
func (h *Hub) Audio(ctx context.Context) (*AudioLease, error) {
	h.mu.Lock()
	for {
		if h.closed {
			h.mu.Unlock()
			return nil, ErrClosed
		}
		if op := h.audioOpen; op != nil {
			h.mu.Unlock()
			if err := op.wait(ctx); err != nil {
				return nil, err
			}
			h.mu.Lock()
			continue
		}
		if h.audio != nil {
			select {
			case <-h.audio.Done():
				// It died on its own (parec exited). Its leases keep their closed
				// feed and fail; this one, and theirs when they come back, get a
				// fresh recording.
				dead := h.audio
				h.audio, h.audioUsers = nil, 0
				h.mu.Unlock()
				dead.Close()
				h.mu.Lock()
				continue
			default:
			}
			lease := h.subscribe()
			h.mu.Unlock()
			return lease, nil
		}
		break
	}

	op := &opening{done: make(chan struct{})}
	h.audioOpen = op
	source := h.source
	h.mu.Unlock()

	rec, err := h.openAudio(source)

	h.mu.Lock()
	defer h.mu.Unlock()
	h.audioOpen = nil
	if err == nil && h.closed {
		rec.Close()
		err = ErrClosed
	}
	op.err = err
	close(op.done)
	if err != nil {
		return nil, err
	}
	h.audio = rec
	return h.subscribe(), nil
}

// subscribe adds a lease on the open recording. h.mu must be held.
func (h *Hub) subscribe() *AudioLease {
	chunks, cancel := h.audio.Subscribe()
	h.audioUsers++
	return &AudioLease{hub: h, rec: h.audio, chunks: chunks, cancel: cancel}
}

// Chunks is this lease's feed of the recording; it closes on Release or when
// the recording ends.
func (l *AudioLease) Chunks() <-chan []float64 { return l.chunks }

// Release gives the lease back; the last one stops the recording. Releasing a
// lease again does nothing; nor does releasing one on a recording that ended
// and has since been replaced, which counts only its own leases.
func (l *AudioLease) Release() {
	l.release.Do(func() {
		l.cancel()
		h := l.hub
		h.mu.Lock()
		var last Recording
		if h.audio == l.rec {
			h.audioUsers--
			if h.audioUsers == 0 {
				last = h.audio
				h.audio = nil
			}
		}
		h.mu.Unlock()
		if last != nil {
			last.Close()
		}
	})
}

// Close stops both captures. Leases still held read nothing more, and new ones
// fail with ErrClosed.
func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	s, a := h.screen, h.audio
	h.screen, h.screenFPS, h.screenLost, h.audio = nil, 0, nil, nil
	h.mu.Unlock()
	if s != nil {
		s.Close()
	}
	if a != nil {
		a.Close()
	}
}

// screenCast is a capturer together with the portal session it captures, so
// stopping one stops both.
type screenCast struct {
	*screen.Capturer
	sess *screen.Session
}

func (c screenCast) Close() error {
	c.Capturer.Close()
	return c.sess.Close()
}

func openScreen(token string, fps int) (ScreenCapture, string, error) {
	sess, err := screen.Open(token)
	if err != nil {
		return nil, "", err
	}
	capturer, err := screen.NewCapturer(sess.FD, sess.NodeID, fps)
	if err != nil {
		sess.Close()
		return nil, "", err
	}
	return screenCast{capturer, sess}, sess.RestoreToken, nil
}

func openAudio(source string) (Recording, error) {
	return audio.Record(source)
}
