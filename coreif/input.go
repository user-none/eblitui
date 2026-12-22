// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package coreif

// Standard d-pad button bit positions (always bits 0-3).
const (
	ButtonUp    = 0
	ButtonDown  = 1
	ButtonLeft  = 2
	ButtonRight = 3
)

// Button describes a system-specific button with its display name
// and bit position in the input bitmask.
type Button struct {
	Name       string
	ID         int    // Bit position in the uint32 bitmask (4+)
	DefaultKey string // Default keyboard key for desktop UI (e.g., "J", "Enter")
	DefaultPad string // Default gamepad button for desktop UI (e.g., "A", "Start")
}

// MaxAnalogTriggers is the number of trigger values AnalogState carries.
const MaxAnalogTriggers = 2

// AnalogInfo describes the analog input a core accepts. A zero value means
// the core takes no analog input.
type AnalogInfo struct {
	// Sticks is the number of analog sticks the core accepts, 0-2. Stick 0
	// is the host's left stick and stick 1 the host's right stick.
	Sticks int

	// Triggers lists the button bit IDs that also carry an analog value, in
	// the order of AnalogState.Triggers. At most MaxAnalogTriggers are used.
	Triggers []int
}

// AnalogStick is the position of one analog stick.
type AnalogStick struct {
	X, Y    float32 // -1..1, negative is left / up
	Present bool    // the stick is sent as analog
}

// AnalogState is a player's analog input for one frame.
type AnalogState struct {
	Sticks [2]AnalogStick

	// StickDpad holds the button bits stick 0 presses through the player's
	// d-pad bindings, in the SetInput bit layout. In practice these are the
	// d-pad bits, but a d-pad direction bound to another button sets that
	// button's bit. Set only when stick 0 is present.
	StickDpad uint32

	// Triggers holds the analog value, 0..1, of each button listed in
	// AnalogInfo.Triggers, in that order.
	Triggers [MaxAnalogTriggers]float32
}

// AnalogInputReceiver is an optional interface a core implements to accept
// analog input. SetAnalog is called every frame for every player, after
// SetInput.
//
// When stick 0 is present, SetInput carries no bits from the stick. A core
// not using stick 0 as analog for the current game ORs StickDpad into its
// buttons. When stick 0 is not present, the UI has already mirrored the
// stick into the SetInput buttons, as for a core without this interface,
// and StickDpad is 0.
type AnalogInputReceiver interface {
	SetAnalog(player int, state AnalogState)
}
