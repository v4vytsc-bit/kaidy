package cover

import (
	"encoding/json"
	"io"
	"os/exec"
	"sync"
	"time"
)

const ueberzugIdentifier = "kaidy-cover"

type ueberzugState struct {
	active bool
	path   string
	x      int
	y      int
	cols   int
	rows   int
}

// UeberzugLayer manages a single background `ueberzugpp layer` process to draw
// pixel-sharp HD cover overlays on X11 and supported Wayland compositors
// (Hyprland, Sway, Wayfire) even inside terminals without Kitty/Sixel graphics.
type UeberzugLayer struct {
	mu         sync.Mutex
	outputMode string
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	doneCh     chan struct{}
	last       ueberzugState
	closed     bool
}

// NewUeberzugLayer creates a lazy UeberzugLayer controller for outputMode ("x11" or "wayland").
func NewUeberzugLayer(outputMode string) *UeberzugLayer {
	return &UeberzugLayer{outputMode: outputMode}
}

// SetOutputMode updates the output mode, restarting the layer if it changed.
func (l *UeberzugLayer) SetOutputMode(outputMode string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.outputMode == outputMode {
		return
	}
	l.stopLocked()
	l.outputMode = outputMode
	l.closed = false
}

func (l *UeberzugLayer) isRunningLocked() bool {
	if l.cmd == nil || l.stdin == nil || l.doneCh == nil {
		return false
	}
	select {
	case <-l.doneCh:
		l.cmd = nil
		l.stdin = nil
		l.doneCh = nil
		l.last = ueberzugState{}
		return false
	default:
		return true
	}
}

func (l *UeberzugLayer) ensureStartedLocked() error {
	if l.closed || l.outputMode == "" {
		return nil
	}
	if l.isRunningLocked() {
		return nil
	}

	bin, err := exec.LookPath("ueberzugpp")
	if err != nil {
		return err
	}

	cmd := exec.Command(bin, "layer", "--silent", "-o", l.outputMode)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return err
	}

	doneCh := make(chan struct{})
	go func(c *exec.Cmd, ch chan struct{}) {
		_ = c.Wait()
		close(ch)
	}(cmd, doneCh)

	l.cmd = cmd
	l.stdin = stdin
	l.doneCh = doneCh
	l.last = ueberzugState{}
	return nil
}

func (l *UeberzugLayer) sendLocked(payload map[string]any) error {
	if l.stdin == nil {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if _, err := l.stdin.Write(raw); err != nil {
		l.stopLocked()
		return err
	}
	return nil
}

// Show displays filePath inside the terminal cell rectangle (x, y, cols, rows).
// Repeated identical requests are deduplicated to avoid flicker.
func (l *UeberzugLayer) Show(filePath string, x, y, cols, rows int) {
	if l == nil {
		return
	}
	if filePath == "" || cols <= 0 || rows <= 0 {
		l.Clear()
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}

	mode := l.outputMode
	if mode == "" {
		mode = UeberzugOutputMode(nil)
		l.outputMode = mode
	}
	if mode == "" {
		return
	}

	target := ueberzugState{
		active: true,
		path:   filePath,
		x:      x,
		y:      y,
		cols:   cols,
		rows:   rows,
	}
	if l.isRunningLocked() && l.last == target {
		return
	}

	if err := l.ensureStartedLocked(); err != nil || l.stdin == nil {
		return
	}

	err := l.sendLocked(map[string]any{
		"action":     "add",
		"identifier": ueberzugIdentifier,
		"path":       filePath,
		"x":          x,
		"y":          y,
		"width":      cols,
		"height":     rows,
		"scaler":     "fit_contain",
	})
	if err == nil {
		l.last = target
	}
}

// Clear removes any active cover overlay without tearing down the daemon.
func (l *UeberzugLayer) Clear() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.last.active {
		return
	}
	if l.isRunningLocked() {
		_ = l.sendLocked(map[string]any{
			"action":     "remove",
			"identifier": ueberzugIdentifier,
		})
	}
	l.last = ueberzugState{}
}

func (l *UeberzugLayer) stopLocked() {
	if l.stdin != nil {
		if l.last.active {
			raw, _ := json.Marshal(map[string]any{
				"action":     "remove",
				"identifier": ueberzugIdentifier,
			})
			_, _ = l.stdin.Write(append(raw, '\n'))
		}
		_ = l.stdin.Close()
		l.stdin = nil
	}
	if l.doneCh != nil && l.cmd != nil {
		select {
		case <-l.doneCh:
		case <-time.After(250 * time.Millisecond):
			if l.cmd.Process != nil {
				_ = l.cmd.Process.Kill()
			}
			select {
			case <-l.doneCh:
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
	l.cmd = nil
	l.doneCh = nil
	l.last = ueberzugState{}
}

// Close stops the background ueberzugpp layer process cleanly.
func (l *UeberzugLayer) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	l.stopLocked()
}
