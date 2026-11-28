// Package bridge is the Go side of the Android app. gomobile binds it to
// Kotlin as two functions: Init once, then Call(method, argsJSON) for
// everything else. The methods mirror the desktop window's.
package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/dov-vai/groovee/internal/app"
	"github.com/dov-vai/groovee/internal/config"
	"github.com/dov-vai/groovee/internal/govee"
	"github.com/dov-vai/groovee/internal/panels"
)

var (
	mu       sync.RWMutex
	filesDir string // holds devices.json
	cache    string // device pictures and the scene catalog

	// port4002 serializes everything that binds :4002 (scans, identify, status
	// reads): the bind has no SO_REUSEADDR outside Discover, so two at once
	// would fail with "address already in use". Held for the whole bind,
	// query and close. Sends bind an ephemeral port and don't need it.
	port4002 sync.Mutex
)

// Init sets where the app keeps its files (devices.json) and caches. Call it
// once before Call.
func Init(files, cacheDir string) {
	mu.Lock()
	defer mu.Unlock()
	filesDir, cache = files, cacheDir
}

// dirs returns the directories given to Init, or an error before it.
func dirs() (files, cacheDir string, err error) {
	mu.RLock()
	defer mu.RUnlock()
	if filesDir == "" || cache == "" {
		return "", "", errors.New("bridge: Init has not been called")
	}
	return filesDir, cache, nil
}

// Call runs one method. args is a JSON array of its positional arguments; the
// result is the JSON of the return value, null for none. A panic comes back as
// an error rather than taking the app down.
func Call(method, args string) (result string, err error) {
	defer func() {
		if r := recover(); r != nil {
			result, err = "", fmt.Errorf("%s: panic: %v", method, r)
		}
	}()
	if _, _, err := dirs(); err != nil {
		return "", err
	}
	fn, ok := methods[method]
	if !ok {
		return "", fmt.Errorf("unknown method %q", method)
	}
	var raw []json.RawMessage
	if err := json.Unmarshal([]byte(args), &raw); err != nil {
		return "", fmt.Errorf("%s: arguments must be a JSON array: %w", method, err)
	}
	v, err := fn(raw)
	if err != nil {
		return "", err
	}
	return encodeResult(v)
}

// encodeResult marshals a result, writing nil slices as [] so an empty list
// reaches JS as an array rather than null.
func encodeResult(v any) (string, error) {
	if v != nil {
		if rv := reflect.ValueOf(v); rv.Kind() == reflect.Slice && rv.IsNil() {
			return "[]", nil
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// parse decodes args into the pointers in dst, one per argument. The count
// must match exactly.
func parse(args []json.RawMessage, dst ...any) error {
	if len(args) != len(dst) {
		return fmt.Errorf("want %d arguments, got %d", len(dst), len(args))
	}
	for i, d := range dst {
		dec := json.NewDecoder(bytes.NewReader(args[i]))
		if err := dec.Decode(d); err != nil {
			return fmt.Errorf("argument %d: %w", i+1, err)
		}
	}
	return nil
}

var methods = map[string]func(args []json.RawMessage) (any, error){
	"Discover": func(args []json.RawMessage) (any, error) {
		if err := parse(args); err != nil {
			return nil, err
		}
		port4002.Lock()
		defer port4002.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return govee.Discover(ctx)
	},
	"Identify": func(args []json.RawMessage) (any, error) {
		var ip string
		if err := parse(args, &ip); err != nil {
			return nil, err
		}
		port4002.Lock()
		defer port4002.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return govee.Identify(ctx, ip)
	},
	"SetPower": func(args []json.RawMessage) (any, error) {
		var ip string
		var on bool
		if err := parse(args, &ip, &on); err != nil {
			return nil, err
		}
		return nil, setPower(ip, on)
	},
	"DeviceOn": func(args []json.RawMessage) (any, error) {
		var ip string
		if err := parse(args, &ip); err != nil {
			return nil, err
		}
		port4002.Lock()
		defer port4002.Unlock()
		if ip == "" {
			return nil, errors.New("no device selected")
		}
		c, err := govee.NewLANController(govee.Device{IP: ip})
		if err != nil {
			return nil, err
		}
		defer c.Close()
		st, err := c.Status()
		if err != nil {
			return nil, err
		}
		return st.PowerOn, nil
	},
	"SetBrightness": func(args []json.RawMessage) (any, error) {
		var ip string
		var percent int
		if err := parse(args, &ip, &percent); err != nil {
			return nil, err
		}
		if ip == "" {
			return nil, nil
		}
		c, err := govee.NewLANController(govee.Device{IP: ip}, govee.WithListenPort(0))
		if err != nil {
			return nil, err
		}
		defer c.Close()
		return nil, c.SetBrightness(percent)
	},
	"DeviceBrightness": func(args []json.RawMessage) (any, error) {
		var ip string
		if err := parse(args, &ip); err != nil {
			return nil, err
		}
		port4002.Lock()
		defer port4002.Unlock()
		if ip == "" {
			return 0, nil
		}
		// Unreadable is 0, not an error, as on the desktop: the caller keeps
		// whatever it had.
		c, err := govee.NewLANController(govee.Device{IP: ip})
		if err != nil {
			return 0, nil
		}
		defer c.Close()
		st, err := c.Status()
		if err != nil {
			return 0, nil
		}
		return st.Brightness, nil
	},
	"Scenes": func(args []json.RawMessage) (any, error) {
		var model string
		if err := parse(args, &model); err != nil {
			return nil, err
		}
		_, dir, err := dirs()
		if err != nil {
			return nil, err
		}
		return panels.Scenes(context.Background(), dir, model)
	},
	"SceneIcon": func(args []json.RawMessage) (any, error) {
		var url string
		if err := parse(args, &url); err != nil {
			return nil, err
		}
		_, dir, err := dirs()
		if err != nil {
			return "", nil
		}
		return panels.SceneIcon(context.Background(), dir, url), nil
	},
	"Products": func(args []json.RawMessage) (any, error) {
		if err := parse(args); err != nil {
			return nil, err
		}
		return panels.Products(), nil
	},
	"DeviceImage": func(args []json.RawMessage) (any, error) {
		var model string
		if err := parse(args, &model); err != nil {
			return nil, err
		}
		_, dir, err := dirs()
		if err != nil {
			return "", nil
		}
		return panels.DeviceImage(context.Background(), dir, model), nil
	},
	"Pieces": func(args []json.RawMessage) (any, error) {
		var model string
		var layout *config.LayoutConfig
		if err := parse(args, &model, &layout); err != nil {
			return nil, err
		}
		return panels.Pieces(model, layout), nil
	},
	"Features": func(args []json.RawMessage) (any, error) {
		var model string
		if err := parse(args, &model); err != nil {
			return nil, err
		}
		return govee.FeaturesFor(model), nil
	},
	"BlinkDevice": func(args []json.RawMessage) (any, error) {
		var ip, model string
		var layout *config.LayoutConfig
		if err := parse(args, &ip, &model, &layout); err != nil {
			return nil, err
		}
		return nil, panels.Blink(ip, model, layout, nil)
	},
	"BlinkPiece": func(args []json.RawMessage) (any, error) {
		var ip, model string
		var layout *config.LayoutConfig
		var piece int
		if err := parse(args, &ip, &model, &layout, &piece); err != nil {
			return nil, err
		}
		segs, err := panels.PieceSegments(model, layout, piece)
		if err != nil {
			return nil, err
		}
		return nil, panels.Blink(ip, model, layout, segs)
	},
	"DefaultDevice": func(args []json.RawMessage) (any, error) {
		var ip, model string
		if err := parse(args, &ip, &model); err != nil {
			return nil, err
		}
		return config.DefaultDevice(ip, model), nil
	},
	"Devices": func(args []json.RawMessage) (any, error) {
		if err := parse(args); err != nil {
			return nil, err
		}
		return loadDevices()
	},
	"SaveDevices": func(args []json.RawMessage) (any, error) {
		var devs []config.DeviceConfig
		if err := parse(args, &devs); err != nil {
			return nil, err
		}
		return nil, saveDevices(devs)
	},
	"Play": func(args []json.RawMessage) (any, error) {
		var dev config.DeviceConfig
		if err := parse(args, &dev); err != nil {
			return nil, err
		}
		return nil, app.PlayDevice(dev)
	},
}

// setPower switches the device at ip on or off. Switching on puts back the
// pieces that were switched off, since a power cycle brings every piece back.
func setPower(ip string, on bool) error {
	if ip == "" {
		return nil
	}
	c, err := govee.NewLANController(govee.Device{IP: ip}, govee.WithListenPort(0))
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.SetPower(on); err != nil {
		return err
	}
	if !on {
		return nil
	}
	if devs, err := loadDevices(); err == nil {
		for _, dev := range devs {
			if dev.IP != ip {
				continue
			}
			if mask, ok := dev.PieceMask(); ok {
				return c.SetPieces(mask)
			}
		}
	}
	return nil
}
