// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/storage"
)

// InputMapping maps button bit IDs to ebiten input types.
// Keyed by the Button.ID (bit position in the uint32 bitmask).
type InputMapping struct {
	Keys    map[int]ebiten.Key                   // bit ID -> keyboard key
	Gamepad map[int]ebiten.StandardGamepadButton // bit ID -> gamepad button
}

// keyNameMap maps short key name strings to ebiten.Key values.
var keyNameMap = map[string]ebiten.Key{
	"A":          ebiten.KeyA,
	"B":          ebiten.KeyB,
	"C":          ebiten.KeyC,
	"D":          ebiten.KeyD,
	"E":          ebiten.KeyE,
	"F":          ebiten.KeyF,
	"G":          ebiten.KeyG,
	"H":          ebiten.KeyH,
	"I":          ebiten.KeyI,
	"J":          ebiten.KeyJ,
	"K":          ebiten.KeyK,
	"L":          ebiten.KeyL,
	"M":          ebiten.KeyM,
	"N":          ebiten.KeyN,
	"O":          ebiten.KeyO,
	"P":          ebiten.KeyP,
	"Q":          ebiten.KeyQ,
	"R":          ebiten.KeyR,
	"S":          ebiten.KeyS,
	"T":          ebiten.KeyT,
	"U":          ebiten.KeyU,
	"V":          ebiten.KeyV,
	"W":          ebiten.KeyW,
	"X":          ebiten.KeyX,
	"Y":          ebiten.KeyY,
	"Z":          ebiten.KeyZ,
	"0":          ebiten.Key0,
	"1":          ebiten.Key1,
	"2":          ebiten.Key2,
	"3":          ebiten.Key3,
	"4":          ebiten.Key4,
	"5":          ebiten.Key5,
	"6":          ebiten.Key6,
	"7":          ebiten.Key7,
	"8":          ebiten.Key8,
	"9":          ebiten.Key9,
	"Enter":      ebiten.KeyEnter,
	"Backspace":  ebiten.KeyBackspace,
	"Space":      ebiten.KeySpace,
	"Semicolon":  ebiten.KeySemicolon,
	"Comma":      ebiten.KeyComma,
	"Period":     ebiten.KeyPeriod,
	"Slash":      ebiten.KeySlash,
	"Tab":        ebiten.KeyTab,
	"Escape":     ebiten.KeyEscape,
	"Shift":      ebiten.KeyShift,
	"ArrowUp":    ebiten.KeyArrowUp,
	"ArrowDown":  ebiten.KeyArrowDown,
	"ArrowLeft":  ebiten.KeyArrowLeft,
	"ArrowRight": ebiten.KeyArrowRight,
	"[":          ebiten.KeyLeftBracket,
	"]":          ebiten.KeyRightBracket,
	"-":          ebiten.KeyMinus,
	"=":          ebiten.KeyEqual,
	"'":          ebiten.KeyApostrophe,
	"F1":         ebiten.KeyF1,
	"F2":         ebiten.KeyF2,
	"F3":         ebiten.KeyF3,
	"F4":         ebiten.KeyF4,
	"F5":         ebiten.KeyF5,
	"F6":         ebiten.KeyF6,
	"F7":         ebiten.KeyF7,
	"F8":         ebiten.KeyF8,
	"F9":         ebiten.KeyF9,
	"F10":        ebiten.KeyF10,
	"F11":        ebiten.KeyF11,
	"F12":        ebiten.KeyF12,
}

// padNameMap maps gamepad button name strings to ebiten StandardGamepadButton values.
var padNameMap = map[string]ebiten.StandardGamepadButton{
	"A":         ebiten.StandardGamepadButtonRightBottom,
	"B":         ebiten.StandardGamepadButtonRightRight,
	"X":         ebiten.StandardGamepadButtonRightLeft,
	"Y":         ebiten.StandardGamepadButtonRightTop,
	"L1":        ebiten.StandardGamepadButtonFrontTopLeft,
	"R1":        ebiten.StandardGamepadButtonFrontTopRight,
	"L2":        ebiten.StandardGamepadButtonFrontBottomLeft,
	"R2":        ebiten.StandardGamepadButtonFrontBottomRight,
	"Start":     ebiten.StandardGamepadButtonCenterRight,
	"Select":    ebiten.StandardGamepadButtonCenterLeft,
	"DpadUp":    ebiten.StandardGamepadButtonLeftTop,
	"DpadDown":  ebiten.StandardGamepadButtonLeftBottom,
	"DpadLeft":  ebiten.StandardGamepadButtonLeftLeft,
	"DpadRight": ebiten.StandardGamepadButtonLeftRight,
	"L3":        ebiten.StandardGamepadButtonLeftStick,
	"R3":        ebiten.StandardGamepadButtonRightStick,
	"Home":      ebiten.StandardGamepadButtonCenterCenter,
}

// reservedKeys are keyboard keys used by the standalone UI for non-gameplay
// functions (menus, save states, etc.). These cannot be assigned as button bindings.
var reservedKeys = map[ebiten.Key]bool{
	ebiten.KeyEscape:      true, // Pause menu
	ebiten.KeyTab:         true, // Achievement overlay
	ebiten.KeyR:           true, // Rewind
	ebiten.KeyF1:          true, // Save state
	ebiten.KeyF2:          true, // Cycle slot
	ebiten.KeyF3:          true, // Load state
	ebiten.KeyF4:          true, // Turbo
	ebiten.KeyF5:          true,
	ebiten.KeyF6:          true,
	ebiten.KeyF7:          true,
	ebiten.KeyF8:          true,
	ebiten.KeyF9:          true,
	ebiten.KeyF10:         true,
	ebiten.KeyF11:         true, // Fullscreen
	ebiten.KeyF12:         true, // Screenshot
	ebiten.KeyShift:       true, // Modifier (Shift+F2)
	ebiten.KeyControl:     true,
	ebiten.KeyAlt:         true,
	ebiten.KeyMeta:        true,
	ebiten.KeyGraveAccent: true, // Performance overlay
}

// Reverse lookup maps (built from keyNameMap/padNameMap at init).
var keyToName map[ebiten.Key]string
var padToName map[ebiten.StandardGamepadButton]string

func init() {
	keyToName = make(map[ebiten.Key]string, len(keyNameMap))
	for name, key := range keyNameMap {
		keyToName[key] = name
	}
	padToName = make(map[ebiten.StandardGamepadButton]string, len(padNameMap))
	for name, btn := range padNameMap {
		padToName[btn] = name
	}
}

// KeyToName converts an ebiten.Key to its name string.
// Returns the name and true if the key has a name, or "" and false otherwise.
func KeyToName(k ebiten.Key) (string, bool) {
	name, ok := keyToName[k]
	return name, ok
}

// PadToName converts an ebiten.StandardGamepadButton to its name string.
// Returns the name and true if the button has a name, or "" and false otherwise.
func PadToName(b ebiten.StandardGamepadButton) (string, bool) {
	name, ok := padToName[b]
	return name, ok
}

// IsReservedKey returns true if the key is reserved for UI functions.
func IsReservedKey(k ebiten.Key) bool {
	return reservedKeys[k]
}

// ParseKey converts a key name string to an ebiten.Key.
// Returns the key and true if the name is valid, or 0 and false otherwise.
func ParseKey(name string) (ebiten.Key, bool) {
	k, ok := keyNameMap[name]
	return k, ok
}

// validKeyName reports whether name is a key that can be bound: known and
// not reserved for the application.
func validKeyName(name string) bool {
	k, ok := ParseKey(name)
	return ok && !reservedKeys[k]
}

// validPadName reports whether name is a known gamepad button.
func validPadName(name string) bool {
	_, ok := ParsePad(name)
	return ok
}

// ParsePad converts a gamepad button name string to an ebiten.StandardGamepadButton.
// Returns the button and true if the name is valid, or 0 and false otherwise.
func ParsePad(name string) (ebiten.StandardGamepadButton, bool) {
	b, ok := padNameMap[name]
	return b, ok
}

// D-pad button names used in config overrides and display.
var dpadButtons = []struct {
	Name       string
	BitID      int
	DefaultKey string
	DefaultPad string
}{
	{"Up", coreif.ButtonUp, "W", "DpadUp"},
	{"Down", coreif.ButtonDown, "S", "DpadDown"},
	{"Left", coreif.ButtonLeft, "A", "DpadLeft"},
	{"Right", coreif.ButtonRight, "D", "DpadRight"},
}

// BuildMappingFromConfig creates an InputMapping using config overrides with
// adaptor defaults as fallback. D-pad defaults are WASD (keyboard) and
// DpadUp/Down/Left/Right (controller). For each button, the override map
// is checked first; if absent or invalid, the adaptor default is used.
func BuildMappingFromConfig(buttons []coreif.Button, kbOverrides, padOverrides map[string]string) InputMapping {
	m := InputMapping{
		Keys:    make(map[int]ebiten.Key),
		Gamepad: make(map[int]ebiten.StandardGamepadButton),
	}

	// D-pad
	for _, dp := range dpadButtons {
		// Keyboard
		if override, ok := kbOverrides[dp.Name]; ok {
			if k, ok := ParseKey(override); ok && !reservedKeys[k] {
				m.Keys[dp.BitID] = k
			}
		} else {
			if k, ok := ParseKey(dp.DefaultKey); ok {
				m.Keys[dp.BitID] = k
			}
		}
		// Controller
		if override, ok := padOverrides[dp.Name]; ok {
			if b, ok := ParsePad(override); ok {
				m.Gamepad[dp.BitID] = b
			}
		} else {
			if b, ok := ParsePad(dp.DefaultPad); ok {
				m.Gamepad[dp.BitID] = b
			}
		}
	}

	// Adaptor buttons
	for _, btn := range buttons {
		// Keyboard
		if override, ok := kbOverrides[btn.Name]; ok {
			if k, ok := ParseKey(override); ok && !reservedKeys[k] {
				m.Keys[btn.ID] = k
			}
		} else if btn.DefaultKey != "" {
			if k, ok := ParseKey(btn.DefaultKey); ok && !reservedKeys[k] {
				m.Keys[btn.ID] = k
			}
		}
		// Controller
		if override, ok := padOverrides[btn.Name]; ok {
			if b, ok := ParsePad(override); ok {
				m.Gamepad[btn.ID] = b
			}
		} else if btn.DefaultPad != "" {
			if b, ok := ParsePad(btn.DefaultPad); ok {
				m.Gamepad[btn.ID] = b
			}
		}
	}

	return m
}

// buildPlayerMappings builds one input mapping per player slot. Each
// player's controller bindings come from their assigned profile; player 1
// also carries the keyboard overrides.
func buildPlayerMappings(systemInfo coreif.SystemInfo, input *storage.InputConfig) [maxPlayers]InputMapping {
	var m [maxPlayers]InputMapping
	for p := 0; p < maxPlayers; p++ {
		var kb, pad map[string]string
		if p == 0 {
			kb = input.P1Keyboard
		}
		if prof := input.PlayerProfile(p); prof != nil {
			pad = prof.Bindings
		}
		m[p] = BuildMappingFromConfig(systemInfo.Buttons, kb, pad)
	}
	return m
}

// ResolveKeyDisplay returns the display string for a button's current keyboard
// binding, checking overrides first then falling back to the provided default.
func ResolveKeyDisplay(buttonName string, defaultKey string, overrides map[string]string) string {
	if override, ok := overrides[buttonName]; ok {
		return override
	}
	if defaultKey != "" {
		return defaultKey
	}
	return ""
}

// ResolvePadDisplay returns the display string for a button's current controller
// binding, checking overrides first then falling back to the provided default.
func ResolvePadDisplay(buttonName string, defaultPad string, overrides map[string]string) string {
	if override, ok := overrides[buttonName]; ok {
		return override
	}
	if defaultPad != "" {
		return defaultPad
	}
	return ""
}

// PollButtons reads P1 input from keyboard and gamepad (including D-pad).
// All buttons including D-pad are in the mapping. With mirrorStick the
// left stick also presses the buttons the D-pad directions are bound to.
// Returns a button bitmask.
func PollButtons(mapping InputMapping, gamepadID ebiten.GamepadID, hasGamepad bool, mirrorStick bool) uint32 {
	var buttons uint32

	// All keyboard-mapped buttons (including D-pad)
	for bitID, key := range mapping.Keys {
		if ebiten.IsKeyPressed(key) {
			buttons |= 1 << uint(bitID)
		}
	}

	if !hasGamepad {
		return buttons
	}

	// All gamepad-mapped buttons (including D-pad)
	for bitID, padBtn := range mapping.Gamepad {
		if ebiten.IsStandardGamepadButtonPressed(gamepadID, padBtn) {
			buttons |= 1 << uint(bitID)
		}
	}

	if mirrorStick {
		buttons |= pollStickDpad(mapping, gamepadID)
	}

	return buttons
}

// PollGamepadButtons reads P2 input from gamepad only (D-pad + mapped
// buttons). No keyboard since that belongs to P1. All D-pad buttons are
// expected in the mapping. With mirrorStick the left stick also presses
// the buttons the D-pad directions are bound to.
func PollGamepadButtons(mapping InputMapping, gamepadID ebiten.GamepadID, mirrorStick bool) uint32 {
	var buttons uint32

	// All gamepad-mapped buttons (including D-pad)
	for bitID, padBtn := range mapping.Gamepad {
		if ebiten.IsStandardGamepadButtonPressed(gamepadID, padBtn) {
			buttons |= 1 << uint(bitID)
		}
	}

	if mirrorStick {
		buttons |= pollStickDpad(mapping, gamepadID)
	}

	return buttons
}

// pollStickDpad reads the left stick and returns the buttons it presses
// through the D-pad bindings (see stickDpadBits).
func pollStickDpad(mapping InputMapping, gamepadID ebiten.GamepadID) uint32 {
	x := ebiten.StandardGamepadAxisValue(gamepadID, ebiten.StandardGamepadAxisLeftStickHorizontal)
	y := ebiten.StandardGamepadAxisValue(gamepadID, ebiten.StandardGamepadAxisLeftStickVertical)
	return stickDpadBits(mapping, x, y)
}

// stickDpadBits returns the bit IDs the D-pad buttons are mapped to, for a
// left stick position past the 0.25 threshold. The stick follows the D-pad
// bindings, so a binding that corrects a controller's directions applies
// to the stick too, and a D-pad direction bound to another button presses
// that button.
func stickDpadBits(mapping InputMapping, x, y float64) uint32 {
	var bits uint32
	for bitID, padBtn := range mapping.Gamepad {
		switch padBtn {
		case ebiten.StandardGamepadButtonLeftLeft:
			if x < -0.25 {
				bits |= 1 << uint(bitID)
			}
		case ebiten.StandardGamepadButtonLeftRight:
			if x > 0.25 {
				bits |= 1 << uint(bitID)
			}
		case ebiten.StandardGamepadButtonLeftTop:
			if y < -0.25 {
				bits |= 1 << uint(bitID)
			}
		case ebiten.StandardGamepadButtonLeftBottom:
			if y > 0.25 {
				bits |= 1 << uint(bitID)
			}
		}
	}
	return bits
}

// PollAnalog reads a player's analog input for a core that accepts it.
// Nothing is sent as analog (a zero state) when the player has no
// connected pad or the profile uses no stick as analog. Otherwise the
// sticks set to analog are sent as present, StickDpad carries the left
// stick through the D-pad bindings, and the trigger values are filled for
// the buttons the core lists in info.Triggers (at most
// coreif.MaxAnalogTriggers). keyboard is true for P1, whose held bound
// keys give a trigger value of 1.
func PollAnalog(mapping InputMapping, info coreif.AnalogInfo, gamepadID ebiten.GamepadID,
	hasGamepad bool, keyboard bool, sticks playerSticks) coreif.AnalogState {
	var s coreif.AnalogState
	if !hasGamepad || (!sticks.leftAnalog && !sticks.rightAnalog) {
		return s
	}

	if sticks.leftAnalog {
		x := ebiten.StandardGamepadAxisValue(gamepadID, ebiten.StandardGamepadAxisLeftStickHorizontal)
		y := ebiten.StandardGamepadAxisValue(gamepadID, ebiten.StandardGamepadAxisLeftStickVertical)
		s.Sticks[0] = coreif.AnalogStick{X: float32(x), Y: float32(y), Present: true}
		s.StickDpad = stickDpadBits(mapping, x, y)
	}
	if sticks.rightAnalog {
		x := ebiten.StandardGamepadAxisValue(gamepadID, ebiten.StandardGamepadAxisRightStickHorizontal)
		y := ebiten.StandardGamepadAxisValue(gamepadID, ebiten.StandardGamepadAxisRightStickVertical)
		s.Sticks[1] = coreif.AnalogStick{X: float32(x), Y: float32(y), Present: true}
	}

	for i, id := range info.Triggers {
		if i >= coreif.MaxAnalogTriggers {
			break
		}
		var v float64
		if padBtn, ok := mapping.Gamepad[id]; ok {
			v = ebiten.StandardGamepadButtonValue(gamepadID, padBtn)
		}
		if keyboard {
			if key, ok := mapping.Keys[id]; ok && ebiten.IsKeyPressed(key) {
				v = 1
			}
		}
		s.Triggers[i] = float32(v)
	}
	return s
}
