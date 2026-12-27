// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"sync"

	"github.com/user-none/eblitui/coreif"
)

const maxPlayers = 2

// SharedInput holds controller state, button bitmasks and analog state,
// written by the Ebiten thread and read by the emulation goroutine. Both
// are set and read under one lock, so a frame never pairs the buttons of
// one poll with the analog state of the next.
type SharedInput struct {
	mu      sync.Mutex
	buttons [maxPlayers]uint32
	analog  [maxPlayers]coreif.AnalogState
}

// Set updates a player's button bitmask and analog state from the Ebiten
// thread.
func (si *SharedInput) Set(player int, buttons uint32, analog coreif.AnalogState) {
	if player < 0 || player >= maxPlayers {
		return
	}
	si.mu.Lock()
	si.buttons[player] = buttons
	si.analog[player] = analog
	si.mu.Unlock()
}

// Read returns the current button bitmasks and analog states for all
// players.
func (si *SharedInput) Read() ([maxPlayers]uint32, [maxPlayers]coreif.AnalogState) {
	si.mu.Lock()
	buttons, analog := si.buttons, si.analog
	si.mu.Unlock()
	return buttons, analog
}

// sharedFrame is one frame and the values delivered with it.
type sharedFrame struct {
	pixels       []byte
	stride       int
	activeHeight int
	par          float64 // Pixel aspect ratio of the frame
}

// SharedFramebuffer passes frames from the emulation goroutine to Ebiten's
// Draw() method. It holds three frames and exchanges them by swapping, so
// pixels are never copied under the lock and neither side waits for the
// other's copy. There is one writer and one reader at a time.
type SharedFramebuffer struct {
	write sharedFrame // used only by Update
	read  sharedFrame // used only by Read and its caller

	mu    sync.Mutex
	ready sharedFrame // latest published frame while fresh is set, otherwise free for Update
	fresh bool        // ready has not been read
}

// NewSharedFramebuffer creates a framebuffer pre-allocated for the
// given screen dimensions (width and height in pixels, 4 bytes per
// pixel). The dimensions are the starting size, not a limit: a larger
// frame grows the buffers when it arrives.
func NewSharedFramebuffer(width, height int) *SharedFramebuffer {
	size := width * height * 4
	return &SharedFramebuffer{
		write: sharedFrame{pixels: make([]byte, size)},
		read:  sharedFrame{pixels: make([]byte, size)},
		ready: sharedFrame{pixels: make([]byte, size)},
	}
}

// Update copies a frame from the core and publishes it, replacing a
// published frame that was not read. It is called from the emulation
// goroutine, or from the Ebiten thread while the emulation goroutine is
// paused (a state load, a rewind step), so never from both at once. A
// frame larger than the write buffer, such as a core rendering above its
// native resolution or a loaded state in a larger video mode, grows the
// buffer to hold it.
func (sf *SharedFramebuffer) Update(pixels []byte, stride, activeHeight int, par float64) {
	n := min(stride*activeHeight, len(pixels))
	f := &sf.write
	if n > cap(f.pixels) {
		f.pixels = make([]byte, n)
	}
	f.pixels = f.pixels[:n]
	copy(f.pixels, pixels)
	f.stride, f.activeHeight, f.par = stride, activeHeight, par

	sf.mu.Lock()
	sf.write, sf.ready = sf.ready, sf.write
	sf.fresh = true
	sf.mu.Unlock()
}

// Read returns the latest published frame, and whether it is new since the
// last call. The pixels are valid until the next call. Before the first
// frame the dimensions are 0.
func (sf *SharedFramebuffer) Read() (pixels []byte, stride, activeHeight int, par float64, changed bool) {
	sf.mu.Lock()
	changed = sf.fresh
	if changed {
		sf.read, sf.ready = sf.ready, sf.read
		sf.fresh = false
	}
	sf.mu.Unlock()
	f := &sf.read
	return f.pixels, f.stride, f.activeHeight, f.par, changed
}

// EmuControl manages pause/resume/stop coordination between the Ebiten
// thread and the emulation goroutine. Both sides share one lock and wait on
// one condition, which is signaled whenever the state changes.
type EmuControl struct {
	mu       sync.Mutex
	cond     *sync.Cond
	pauseReq bool // the Ebiten thread wants the goroutine paused
	paused   bool // the goroutine is paused; set only by the goroutine
	stopped  bool // the goroutine is to exit
}

// NewEmuControl creates a new emulation control.
func NewEmuControl() *EmuControl {
	ec := &EmuControl{}
	ec.cond = sync.NewCond(&ec.mu)
	return ec
}

// RequestPause asks the emulation goroutine to pause and blocks until it
// is paused or stopped.
func (ec *EmuControl) RequestPause() {
	ec.mu.Lock()
	defer ec.mu.Unlock()
	ec.pauseReq = true
	for !ec.paused && !ec.stopped {
		ec.cond.Wait()
	}
}

// RequestResume lets the emulation goroutine continue. It does not wait for
// the goroutine to leave its pause.
func (ec *EmuControl) RequestResume() {
	ec.mu.Lock()
	ec.pauseReq = false
	ec.cond.Broadcast()
	ec.mu.Unlock()
}

// CheckPause is called by the emulation goroutine between frames. While a
// pause is requested it marks itself paused and waits. Returns false if the
// goroutine should exit.
func (ec *EmuControl) CheckPause() bool {
	ec.mu.Lock()
	defer ec.mu.Unlock()
	for ec.pauseReq && !ec.stopped {
		if !ec.paused {
			ec.paused = true
			ec.cond.Broadcast()
		}
		ec.cond.Wait()
	}
	ec.paused = false
	return !ec.stopped
}

// Stop signals the emulation goroutine to exit and releases a pending
// RequestPause.
func (ec *EmuControl) Stop() {
	ec.mu.Lock()
	ec.stopped = true
	ec.pauseReq = false
	ec.cond.Broadcast()
	ec.mu.Unlock()
}

// IsPaused returns true if the emulation goroutine is currently paused.
func (ec *EmuControl) IsPaused() bool {
	ec.mu.Lock()
	defer ec.mu.Unlock()
	return ec.paused
}
