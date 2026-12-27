package desktop

import (
	"bytes"
	"testing"
	"time"

	"github.com/user-none/eblitui/coreif"
)

func TestSharedInput_SetAndRead(t *testing.T) {
	si := &SharedInput{}
	a0 := coreif.AnalogState{StickDpad: 1 << coreif.ButtonUp}
	a0.Sticks[0] = coreif.AnalogStick{X: 0.5, Y: -0.5, Present: true}
	a0.Triggers[0] = 0.25

	// Set player 0
	si.Set(0, 0b1010_0101, a0)

	buttons, analog := si.Read()
	if buttons[0] != 0b1010_0101 {
		t.Fatalf("player 0 mismatch: expected 0x%X, got 0x%X", uint32(0b1010_0101), buttons[0])
	}
	if analog[0] != a0 {
		t.Fatalf("player 0 analog mismatch: expected %+v, got %+v", a0, analog[0])
	}
	if buttons[1] != 0 || analog[1] != (coreif.AnalogState{}) {
		t.Fatalf("player 1 should be zero, got 0x%X %+v", buttons[1], analog[1])
	}

	// Set player 1
	si.Set(1, 0xFF, coreif.AnalogState{})
	buttons, analog = si.Read()
	if buttons[0] != 0b1010_0101 || analog[0] != a0 {
		t.Fatalf("player 0 changed unexpectedly: 0x%X %+v", buttons[0], analog[0])
	}
	if buttons[1] != 0xFF {
		t.Fatalf("player 1 mismatch: expected 0xFF, got 0x%X", buttons[1])
	}

	// Out-of-range player should be ignored
	si.Set(-1, 0xDEAD, a0)
	si.Set(maxPlayers, 0xDEAD, a0)
	buttons, analog = si.Read()
	if buttons[0] != 0b1010_0101 || buttons[1] != 0xFF || analog[1] != (coreif.AnalogState{}) {
		t.Fatal("out-of-range Set should not change state")
	}
}

func TestSharedFramebuffer_UpdateAndRead(t *testing.T) {
	sf := NewSharedFramebuffer(256, 224)

	// Create some test pixel data
	stride := 256 * 4
	height := 192
	pixels := make([]byte, stride*height)
	for i := range pixels {
		pixels[i] = byte(i % 256)
	}

	sf.Update(pixels, stride, height, 1.25)

	readPixels, readStride, readHeight, readPAR, changed := sf.Read()

	if !changed {
		t.Fatal("first read of a frame should report it as changed")
	}
	if readStride != stride {
		t.Fatalf("stride mismatch: expected %d, got %d", stride, readStride)
	}
	if readHeight != height {
		t.Fatalf("height mismatch: expected %d, got %d", height, readHeight)
	}
	if readPAR != 1.25 {
		t.Fatalf("par mismatch: expected 1.25, got %v", readPAR)
	}

	// Verify pixel data (readPixels is a copy, safe to use)
	for i := 0; i < stride*height; i++ {
		if readPixels[i] != pixels[i] {
			t.Fatalf("pixel mismatch at %d: expected %d, got %d", i, pixels[i], readPixels[i])
		}
	}
}

// testFrame is a frame of the given width and height whose bytes
// identify their position, offset by seed.
func testFrame(width, height, seed int) (pixels []byte, stride int) {
	stride = width * 4
	pixels = make([]byte, stride*height)
	for i := range pixels {
		pixels[i] = byte(i*7 + seed)
	}
	return pixels, stride
}

// checkFrame fails unless Read returns the frame whole.
func checkFrame(t *testing.T, sf *SharedFramebuffer, want []byte, stride, height int) {
	t.Helper()
	got, gotStride, gotHeight, _, _ := sf.Read()
	if gotStride != stride || gotHeight != height {
		t.Fatalf("stride %d height %d, want %d and %d", gotStride, gotHeight, stride, height)
	}
	if len(got) < stride*height {
		t.Fatalf("read %d bytes, want at least %d", len(got), stride*height)
	}
	for i := range stride * height {
		if got[i] != want[i] {
			t.Fatalf("byte %d = %d, want %d", i, got[i], want[i])
		}
	}
}

// TestSharedFramebuffer_GrowsForLargerFrame holds a frame larger than
// the starting size, as a core rendering above its native resolution
// sends, to being read whole, and a smaller frame after it to being
// read from the front of the grown buffers.
func TestSharedFramebuffer_GrowsForLargerFrame(t *testing.T) {
	sf := NewSharedFramebuffer(704, 512)
	large, largeStride := testFrame(1408, 448, 3)
	sf.Update(large, largeStride, 448, 1.0)
	checkFrame(t, sf, large, largeStride, 448)
	small, smallStride := testFrame(320, 224, 9)
	sf.Update(small, smallStride, 224, 1.0)
	checkFrame(t, sf, small, smallStride, 224)
}

// TestSharedFramebuffer_LargerFrameBetweenFrames holds a larger frame
// arriving between two reads, as a state loaded in a larger video
// mode delivers it, to being read whole, and the snapshot the earlier
// read returned to being left as it was.
func TestSharedFramebuffer_LargerFrameBetweenFrames(t *testing.T) {
	sf := NewSharedFramebuffer(704, 512)
	small, smallStride := testFrame(352, 240, 1)
	sf.Update(small, smallStride, 240, 1.0)
	held, _, _, _, _ := sf.Read()
	snapshot := append([]byte(nil), held[:smallStride*240]...)
	large, largeStride := testFrame(1408, 1024, 5)
	sf.Update(large, largeStride, 1024, 1.0)
	checkFrame(t, sf, large, largeStride, 1024)
	for i := range snapshot {
		if held[i] != snapshot[i] {
			t.Fatalf("held snapshot byte %d changed to %d, was %d", i, held[i], snapshot[i])
		}
	}
}

// TestSharedFramebuffer_Changed holds Read to reporting a change once per
// published frame, and to returning the same frame until the next one.
func TestSharedFramebuffer_Changed(t *testing.T) {
	sf := NewSharedFramebuffer(8, 8)
	if _, _, height, _, changed := sf.Read(); changed || height != 0 {
		t.Fatalf("before a frame: changed %v height %d, want false and 0", changed, height)
	}

	frame, stride := testFrame(8, 8, 1)
	sf.Update(frame, stride, 8, 1.5)
	for i, want := range []bool{true, false, false} {
		got, gotStride, gotHeight, gotPAR, changed := sf.Read()
		if changed != want {
			t.Fatalf("read %d: changed %v, want %v", i, changed, want)
		}
		if gotStride != stride || gotHeight != 8 || gotPAR != 1.5 || !bytes.Equal(got, frame) {
			t.Fatalf("read %d did not return the published frame", i)
		}
	}
}

// TestSharedFramebuffer_LatestFrame holds Read to returning the newest of
// several frames published since the last read, and the frame being read to
// being left alone by them.
func TestSharedFramebuffer_LatestFrame(t *testing.T) {
	sf := NewSharedFramebuffer(8, 8)
	first, stride := testFrame(8, 8, 1)
	sf.Update(first, stride, 8, 1.0)
	held, _, _, _, _ := sf.Read()

	var last []byte
	for seed := 2; seed <= 6; seed++ {
		last, _ = testFrame(8, 8, seed)
		sf.Update(last, stride, 8, 1.0)
		if !bytes.Equal(held, first) {
			t.Fatalf("frame being read was changed by update %d", seed)
		}
	}
	checkFrame(t, sf, last, stride, 8)
	if _, _, _, _, changed := sf.Read(); changed {
		t.Fatal("frames replaced before a read should not be reported later")
	}
}

// TestSharedFramebuffer_Concurrent publishes frames of varying size on one
// goroutine while another reads, and holds every read to a whole frame with
// its own dimensions and pixel aspect ratio, in the order published.
func TestSharedFramebuffer_Concurrent(t *testing.T) {
	const frames = 2000
	sf := NewSharedFramebuffer(8, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 1; i <= frames; i++ {
			width, height := 8+i%5, 8+i%3
			sf.Update(bytes.Repeat([]byte{byte(i)}, width*4*height), width*4, height, float64(i))
		}
	}()

	last := 0
	check := func() {
		pixels, stride, height, par, changed := sf.Read()
		i := int(par)
		if changed != (i != last) || i < last {
			t.Fatalf("read frame %d after %d with changed %v", i, last, changed)
		}
		last = i
		if i == 0 {
			return
		}
		if stride != (8+i%5)*4 || height != 8+i%3 || len(pixels) != stride*height {
			t.Fatalf("frame %d: stride %d height %d len %d", i, stride, height, len(pixels))
		}
		if bytes.Count(pixels, []byte{byte(i)}) != len(pixels) {
			t.Fatalf("frame %d holds pixels of another frame", i)
		}
	}
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		check()
	}
	if last != frames {
		t.Fatalf("last frame read %d, want %d", last, frames)
	}
}

func TestEmuControl_PauseResume(t *testing.T) {
	ec := NewEmuControl()

	// Start an emulation goroutine
	paused := make(chan struct{})
	resumed := make(chan struct{})
	done := make(chan struct{})

	go func() {
		defer close(done)
		for {
			if !ec.CheckPause() {
				return
			}
			// Signal that we completed a CheckPause cycle
			select {
			case paused <- struct{}{}:
			default:
			}
			time.Sleep(time.Millisecond)
		}
	}()

	// Wait a bit for goroutine to start
	time.Sleep(20 * time.Millisecond)

	// Request pause (should block until ack)
	ec.RequestPause()

	if !ec.IsPaused() {
		t.Fatal("expected paused after RequestPause")
	}

	// Resume
	go func() {
		ec.RequestResume()
		close(resumed)
	}()
	<-resumed

	// Wait a bit for goroutine to resume
	time.Sleep(20 * time.Millisecond)

	if ec.IsPaused() {
		t.Fatal("expected not paused after RequestResume")
	}

	// Stop
	ec.Stop()
	<-done
}

func TestEmuControl_Stop(t *testing.T) {
	ec := NewEmuControl()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for ec.CheckPause() {
			time.Sleep(time.Millisecond)
		}
	}()

	ec.Stop()

	select {
	case <-done:
		// Goroutine exited
	case <-time.After(time.Second):
		t.Fatal("goroutine did not exit after Stop")
	}
}

func TestEmuControl_StopWhilePaused(t *testing.T) {
	ec := NewEmuControl()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if !ec.CheckPause() {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()

	// Pause first
	ec.RequestPause()

	// Stop while paused — should unblock the goroutine
	ec.Stop()

	select {
	case <-done:
		// Goroutine exited
	case <-time.After(time.Second):
		t.Fatal("goroutine did not exit after Stop while paused")
	}
}

func TestEmuControl_DoubleRequestPause(t *testing.T) {
	ec := NewEmuControl()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if !ec.CheckPause() {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()

	// First pause
	ec.RequestPause()

	// Second pause should be a no-op (already paused)
	ec.RequestPause()

	if !ec.IsPaused() {
		t.Fatal("expected still paused")
	}

	ec.Stop()
	<-done
}

// TestEmuControl_PauseRightAfterResume tests that a pause requested right
// after a resume, while the emulation goroutine is still waiting in its
// pause loop, is acknowledged rather than waiting forever.
func TestEmuControl_PauseRightAfterResume(t *testing.T) {
	ec := NewEmuControl()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for ec.CheckPause() {
			time.Sleep(time.Millisecond)
		}
	}()

	// pause fails the test if the pause is not acknowledged in time
	pause := func(i int) {
		acked := make(chan struct{})
		go func() {
			ec.RequestPause()
			close(acked)
		}()
		select {
		case <-acked:
		case <-time.After(2 * time.Second):
			t.Fatalf("pause %d after a resume was never acknowledged", i)
		}
	}

	pause(0)
	for i := 1; i <= 50; i++ {
		ec.RequestResume()
		pause(i)
		if !ec.IsPaused() {
			t.Fatalf("pause %d: expected paused", i)
		}
	}

	ec.Stop()
	<-done
}
