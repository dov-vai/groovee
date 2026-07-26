package audio

import (
	"os/exec"
	"strings"
)

// Source is a selectable audio input (a PulseAudio/PipeWire source). Monitors of
// output devices are what "system audio" capture uses; real inputs (mics) also
// appear.
type Source struct {
	Name        string // the source name passed to parec (-d)
	Description string // human-friendly label
	Monitor     bool   // true if this is an output's monitor
}

// Sources lists the available capture sources via pactl. Returns an empty list
// (no error) when pactl isn't available, so the UI can fall back to the default.
func Sources() []Source {
	out, err := exec.Command("pactl", "list", "sources").Output()
	if err != nil {
		return nil
	}

	var sources []Source
	var cur Source
	inBlock := false
	flush := func() {
		if inBlock && cur.Name != "" {
			cur.Monitor = strings.HasSuffix(cur.Name, ".monitor")
			if cur.Description == "" {
				cur.Description = cur.Name
			}
			sources = append(sources, cur)
		}
	}
	for _, line := range strings.Split(string(out), "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "Source #"):
			flush()
			cur = Source{}
			inBlock = true
		case strings.HasPrefix(t, "Name:"):
			cur.Name = strings.TrimSpace(strings.TrimPrefix(t, "Name:"))
		case strings.HasPrefix(t, "Description:"):
			cur.Description = strings.TrimSpace(strings.TrimPrefix(t, "Description:"))
		}
	}
	flush()
	return sources
}
