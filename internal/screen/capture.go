package screen

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

// Capture resolution. The whole screen is downscaled to this size by GStreamer
// (on the GPU) before it reaches us, so edge sampling averages only a few
// hundred pixels per frame instead of millions. 96x54 keeps ~5 rows per zone
// for a 10-segment bar while staying tiny.
const (
	CaptureWidth  = 96
	CaptureHeight = 54
)

// Frame is one downscaled RGB frame (3 bytes per pixel, row-major, top-left
// origin).
type Frame struct {
	W, H int
	Pix  []byte
}

// At returns the pixel at (x,y). Callers stay in bounds (0..W, 0..H).
func (f *Frame) At(x, y int) (r, g, b uint8) {
	i := (y*f.W + x) * 3
	return f.Pix[i], f.Pix[i+1], f.Pix[i+2]
}

// Capturer runs a GStreamer pipeline that opens a PipeWire node and streams
// downscaled RGB frames. The newest frame is kept; Latest never blocks.
type Capturer struct {
	cmd  *exec.Cmd
	done chan struct{} // closed once no more frames will come

	mu     sync.RWMutex
	latest *Frame
}

// NewCapturer starts capturing node from the given PipeWire remote fd at fps.
// The pipeline downscales to CaptureWidth x CaptureHeight and emits raw RGB.
func NewCapturer(pipewireFD int, node uint32, fps int) (*Capturer, error) {
	if fps <= 0 {
		fps = 30
	}
	// The PipeWire fd is passed to the child via ExtraFiles, where it becomes
	// fd 3; pipewiresrc connects to it and to the chosen node `path`.
	pipeline := []string{
		"-q",
		"pipewiresrc", "fd=3", fmt.Sprintf("path=%d", node),
		"!", "videorate",
		"!", fmt.Sprintf("video/x-raw,framerate=%d/1", fps),
		"!", "videoscale",
		"!", "videoconvert",
		"!", fmt.Sprintf("video/x-raw,format=RGB,width=%d,height=%d", CaptureWidth, CaptureHeight),
		// sync=false: emit frames as they arrive, don't pace to the clock (low latency).
		"!", "fdsink", "fd=1", "sync=false",
	}

	cmd := exec.Command("gst-launch-1.0", pipeline...)
	cmd.ExtraFiles = []*os.File{os.NewFile(uintptr(pipewireFD), "pipewire")}
	cmd.Stderr = os.Stderr // surface GStreamer errors to the user

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start gst-launch (is gstreamer installed?): %w", err)
	}

	c := &Capturer{cmd: cmd, done: make(chan struct{})}
	go c.readFrames(stdout)
	return c, nil
}

// readFrames reads fixed-size RGB frames until the pipe closes.
func (c *Capturer) readFrames(r io.ReadCloser) {
	defer close(c.done)
	frameSize := CaptureWidth * CaptureHeight * 3
	for {
		buf := make([]byte, frameSize)
		if _, err := io.ReadFull(r, buf); err != nil {
			return // pipeline ended
		}
		f := &Frame{W: CaptureWidth, H: CaptureHeight, Pix: buf}
		c.mu.Lock()
		c.latest = f
		c.mu.Unlock()
	}
}

// Latest returns the most recent frame, or nil before the first one arrives.
func (c *Capturer) Latest() *Frame {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latest
}

// Done closes once the pipeline has stopped sending frames, whether closed or
// because gst-launch exited on its own.
func (c *Capturer) Done() <-chan struct{} { return c.done }

// Close stops the pipeline.
func (c *Capturer) Close() error {
	if c.cmd.Process != nil {
		c.cmd.Process.Signal(syscall.SIGTERM)
		c.cmd.Wait()
	}
	return nil
}

func closeFD(fd int) { syscall.Close(fd) }
