package desktop

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/storage"
)

func TestParseKeyValid(t *testing.T) {
	tests := []struct {
		name string
		want ebiten.Key
	}{
		{"J", ebiten.KeyJ},
		{"K", ebiten.KeyK},
		{"Enter", ebiten.KeyEnter},
		{"Semicolon", ebiten.KeySemicolon},
		{"Space", ebiten.KeySpace},
		{"F5", ebiten.KeyF5},
		{"ArrowUp", ebiten.KeyArrowUp},
		{"ArrowDown", ebiten.KeyArrowDown},
		{"0", ebiten.Key0},
		{"9", ebiten.Key9},
		{"[", ebiten.KeyLeftBracket},
		{"]", ebiten.KeyRightBracket},
	}
	for _, tt := range tests {
		k, ok := ParseKey(tt.name)
		if !ok {
			t.Errorf("ParseKey(%q) returned false, want true", tt.name)
		}
		if k != tt.want {
			t.Errorf("ParseKey(%q) = %v, want %v", tt.name, k, tt.want)
		}
	}
}

func TestParseKeyInvalid(t *testing.T) {
	invalids := []string{"", "jj", "enter", "ENTER", "F13", "Unknown"}
	for _, name := range invalids {
		_, ok := ParseKey(name)
		if ok {
			t.Errorf("ParseKey(%q) returned true, want false", name)
		}
	}
}

func TestParsePadValid(t *testing.T) {
	tests := []struct {
		name string
		want ebiten.StandardGamepadButton
	}{
		{"A", ebiten.StandardGamepadButtonRightBottom},
		{"B", ebiten.StandardGamepadButtonRightRight},
		{"X", ebiten.StandardGamepadButtonRightLeft},
		{"Y", ebiten.StandardGamepadButtonRightTop},
		{"L1", ebiten.StandardGamepadButtonFrontTopLeft},
		{"R1", ebiten.StandardGamepadButtonFrontTopRight},
		{"Start", ebiten.StandardGamepadButtonCenterRight},
		{"Select", ebiten.StandardGamepadButtonCenterLeft},
		{"DpadUp", ebiten.StandardGamepadButtonLeftTop},
		{"DpadDown", ebiten.StandardGamepadButtonLeftBottom},
		{"DpadLeft", ebiten.StandardGamepadButtonLeftLeft},
		{"DpadRight", ebiten.StandardGamepadButtonLeftRight},
		{"L3", ebiten.StandardGamepadButtonLeftStick},
		{"R3", ebiten.StandardGamepadButtonRightStick},
		{"Home", ebiten.StandardGamepadButtonCenterCenter},
	}
	for _, tt := range tests {
		b, ok := ParsePad(tt.name)
		if !ok {
			t.Errorf("ParsePad(%q) returned false, want true", tt.name)
		}
		if b != tt.want {
			t.Errorf("ParsePad(%q) = %v, want %v", tt.name, b, tt.want)
		}
	}
}

func TestParsePadInvalid(t *testing.T) {
	invalids := []string{"", "a", "start", "Unknown"}
	for _, name := range invalids {
		_, ok := ParsePad(name)
		if ok {
			t.Errorf("ParsePad(%q) returned true, want false", name)
		}
	}
}

func TestKeyToName(t *testing.T) {
	name, ok := KeyToName(ebiten.KeyJ)
	if !ok {
		t.Error("KeyToName(KeyJ) returned false")
	}
	if name != "J" {
		t.Errorf("KeyToName(KeyJ) = %q, want %q", name, "J")
	}

	name, ok = KeyToName(ebiten.KeyArrowUp)
	if !ok {
		t.Error("KeyToName(KeyArrowUp) returned false")
	}
	if name != "ArrowUp" {
		t.Errorf("KeyToName(KeyArrowUp) = %q, want %q", name, "ArrowUp")
	}
}

func TestPadToName(t *testing.T) {
	name, ok := PadToName(ebiten.StandardGamepadButtonRightBottom)
	if !ok {
		t.Error("PadToName(RightBottom) returned false")
	}
	if name != "A" {
		t.Errorf("PadToName(RightBottom) = %q, want %q", name, "A")
	}

	name, ok = PadToName(ebiten.StandardGamepadButtonLeftTop)
	if !ok {
		t.Error("PadToName(LeftTop) returned false")
	}
	if name != "DpadUp" {
		t.Errorf("PadToName(LeftTop) = %q, want %q", name, "DpadUp")
	}
}

func TestIsReservedKey(t *testing.T) {
	if !IsReservedKey(ebiten.KeyEscape) {
		t.Error("Escape should be reserved")
	}
	if !IsReservedKey(ebiten.KeyF1) {
		t.Error("F1 should be reserved")
	}
	if !IsReservedKey(ebiten.KeyControl) {
		t.Error("Control should be reserved")
	}
	if IsReservedKey(ebiten.KeyJ) {
		t.Error("J should not be reserved")
	}
	if IsReservedKey(ebiten.KeyW) {
		t.Error("W should not be reserved (d-pad keys are now mappable)")
	}
}

// D-pad count: 4 keys + 4 gamepad buttons are always included in the
// default mapping
const dpadKeyCount = 4
const dpadPadCount = 4

func TestDefaultMappingGenesis6Button(t *testing.T) {
	buttons := []coreif.Button{
		{Name: "A", ID: 4, DefaultKey: "J", DefaultPad: "A"},
		{Name: "B", ID: 5, DefaultKey: "K", DefaultPad: "B"},
		{Name: "C", ID: 6, DefaultKey: "L", DefaultPad: "R1"},
		{Name: "X", ID: 8, DefaultKey: "U", DefaultPad: "X"},
		{Name: "Y", ID: 9, DefaultKey: "I", DefaultPad: "Y"},
		{Name: "Z", ID: 10, DefaultKey: "O", DefaultPad: "L1"},
		{Name: "Start", ID: 7, DefaultKey: "Enter", DefaultPad: "Start"},
	}

	m := BuildMappingFromConfig(buttons, nil, nil)

	// Verify adaptor keyboard mappings (d-pad is also included)
	expectedKeys := map[int]ebiten.Key{
		coreif.ButtonUp:    ebiten.KeyW,
		coreif.ButtonDown:  ebiten.KeyS,
		coreif.ButtonLeft:  ebiten.KeyA,
		coreif.ButtonRight: ebiten.KeyD,
		4:                  ebiten.KeyJ,
		5:                  ebiten.KeyK,
		6:                  ebiten.KeyL,
		8:                  ebiten.KeyU,
		9:                  ebiten.KeyI,
		10:                 ebiten.KeyO,
		7:                  ebiten.KeyEnter,
	}
	if len(m.Keys) != len(expectedKeys) {
		t.Errorf("Keys map has %d entries, want %d", len(m.Keys), len(expectedKeys))
	}
	for id, want := range expectedKeys {
		got, ok := m.Keys[id]
		if !ok {
			t.Errorf("Keys[%d] missing", id)
			continue
		}
		if got != want {
			t.Errorf("Keys[%d] = %v, want %v", id, got, want)
		}
	}

	// Verify all gamepad mappings
	expectedPad := map[int]ebiten.StandardGamepadButton{
		coreif.ButtonUp:    ebiten.StandardGamepadButtonLeftTop,
		coreif.ButtonDown:  ebiten.StandardGamepadButtonLeftBottom,
		coreif.ButtonLeft:  ebiten.StandardGamepadButtonLeftLeft,
		coreif.ButtonRight: ebiten.StandardGamepadButtonLeftRight,
		4:                  ebiten.StandardGamepadButtonRightBottom,
		5:                  ebiten.StandardGamepadButtonRightRight,
		6:                  ebiten.StandardGamepadButtonFrontTopRight,
		8:                  ebiten.StandardGamepadButtonRightLeft,
		9:                  ebiten.StandardGamepadButtonRightTop,
		10:                 ebiten.StandardGamepadButtonFrontTopLeft,
		7:                  ebiten.StandardGamepadButtonCenterRight,
	}
	if len(m.Gamepad) != len(expectedPad) {
		t.Errorf("Gamepad map has %d entries, want %d", len(m.Gamepad), len(expectedPad))
	}
	for id, want := range expectedPad {
		got, ok := m.Gamepad[id]
		if !ok {
			t.Errorf("Gamepad[%d] missing", id)
			continue
		}
		if got != want {
			t.Errorf("Gamepad[%d] = %v, want %v", id, got, want)
		}
	}
}

func TestDefaultMapping3Button(t *testing.T) {
	buttons := []coreif.Button{
		{Name: "A", ID: 4, DefaultKey: "J", DefaultPad: "A"},
		{Name: "B", ID: 5, DefaultKey: "K", DefaultPad: "B"},
		{Name: "C", ID: 6, DefaultKey: "L", DefaultPad: "R1"},
		{Name: "Start", ID: 7, DefaultKey: "Enter", DefaultPad: "Start"},
	}

	m := BuildMappingFromConfig(buttons, nil, nil)

	// 4 d-pad + 4 adaptor buttons
	if len(m.Keys) != dpadKeyCount+4 {
		t.Errorf("Keys map has %d entries, want %d", len(m.Keys), dpadKeyCount+4)
	}
	if len(m.Gamepad) != dpadPadCount+4 {
		t.Errorf("Gamepad map has %d entries, want %d", len(m.Gamepad), dpadPadCount+4)
	}

	// Verify no entries for X/Y/Z bit IDs
	for _, id := range []int{8, 9, 10} {
		if _, ok := m.Keys[id]; ok {
			t.Errorf("Keys[%d] should not exist for 3-button layout", id)
		}
		if _, ok := m.Gamepad[id]; ok {
			t.Errorf("Gamepad[%d] should not exist for 3-button layout", id)
		}
	}
}

func TestDefaultMappingEmptyDefaults(t *testing.T) {
	buttons := []coreif.Button{
		{Name: "A", ID: 4},
		{Name: "B", ID: 5},
	}

	m := BuildMappingFromConfig(buttons, nil, nil)

	// D-pad defaults are always included
	if len(m.Keys) != dpadKeyCount {
		t.Errorf("Keys map has %d entries, want %d (d-pad only)", len(m.Keys), dpadKeyCount)
	}
	if len(m.Gamepad) != dpadPadCount {
		t.Errorf("Gamepad map has %d entries, want %d (d-pad only)", len(m.Gamepad), dpadPadCount)
	}
}

func TestDefaultMappingReservedKeysSkipped(t *testing.T) {
	// Reserved keys that the standalone UI uses for non-gameplay functions
	reservedNames := []string{
		"Escape", "Tab", "R", // Menu, overlay, rewind
		"F1", "F2", "F3", "F4", // Save state, turbo
		"F11", "F12", // Fullscreen, screenshot
		"Shift", // Modifier
	}

	for _, name := range reservedNames {
		buttons := []coreif.Button{
			{Name: "Test", ID: 4, DefaultKey: name, DefaultPad: "A"},
		}
		m := BuildMappingFromConfig(buttons, nil, nil)
		if _, ok := m.Keys[4]; ok {
			t.Errorf("Reserved key %q was not skipped for adaptor button", name)
		}
		// Gamepad should still be mapped
		if _, ok := m.Gamepad[4]; !ok {
			t.Errorf("Gamepad mapping missing when key %q was reserved", name)
		}
	}
}

func TestDefaultMappingUnknownStringsSkipped(t *testing.T) {
	buttons := []coreif.Button{
		{Name: "A", ID: 4, DefaultKey: "BadKey", DefaultPad: "BadPad"},
	}

	m := BuildMappingFromConfig(buttons, nil, nil)

	// D-pad defaults are still included; only the adaptor button with bad names is skipped
	if len(m.Keys) != dpadKeyCount {
		t.Errorf("Keys map has %d entries, want %d for unknown key", len(m.Keys), dpadKeyCount)
	}
	if len(m.Gamepad) != dpadPadCount {
		t.Errorf("Gamepad map has %d entries, want %d for unknown pad", len(m.Gamepad), dpadPadCount)
	}
}

func TestBuildMappingFromConfigDefaults(t *testing.T) {
	buttons := []coreif.Button{
		{Name: "A", ID: 4, DefaultKey: "J", DefaultPad: "A"},
		{Name: "Start", ID: 7, DefaultKey: "Enter", DefaultPad: "Start"},
	}

	// Empty overrides = all defaults
	m := BuildMappingFromConfig(buttons, nil, nil)

	// D-pad defaults
	if m.Keys[coreif.ButtonUp] != ebiten.KeyW {
		t.Error("expected d-pad up = W")
	}
	if m.Keys[coreif.ButtonDown] != ebiten.KeyS {
		t.Error("expected d-pad down = S")
	}
	if m.Gamepad[coreif.ButtonUp] != ebiten.StandardGamepadButtonLeftTop {
		t.Error("expected d-pad up = DpadUp")
	}

	// Adaptor defaults
	if m.Keys[4] != ebiten.KeyJ {
		t.Error("expected A button = J")
	}
	if m.Gamepad[7] != ebiten.StandardGamepadButtonCenterRight {
		t.Error("expected Start = CenterRight")
	}
}

func TestStickDpadBits(t *testing.T) {
	m := BuildMappingFromConfig(nil, nil, nil)
	const (
		up    = 1 << coreif.ButtonUp
		down  = 1 << coreif.ButtonDown
		left  = 1 << coreif.ButtonLeft
		right = 1 << coreif.ButtonRight
	)
	tests := []struct {
		name string
		x, y float64
		want uint32
	}{
		{"center", 0, 0, 0},
		{"at threshold", 0.25, -0.25, 0},
		{"past threshold left", -0.26, 0, left},
		{"right", 1, 0, right},
		{"up", 0, -1, up},
		{"down", 0, 1, down},
		{"up-right diagonal", 0.7, -0.7, up | right},
		{"down-left diagonal", -0.7, 0.7, down | left},
	}
	for _, tt := range tests {
		if got := stickDpadBits(m, tt.x, tt.y); got != tt.want {
			t.Errorf("%s: stickDpadBits(%v, %v) = 0x%X, want 0x%X", tt.name, tt.x, tt.y, got, tt.want)
		}
	}
}

func TestStickDpadBitsFollowsBindings(t *testing.T) {
	buttons := []coreif.Button{{Name: "Start", ID: 7, DefaultPad: "Start"}}

	// Up and Down swapped: the stick follows the corrected directions.
	m := BuildMappingFromConfig(buttons, nil, map[string]string{"Up": "DpadDown", "Down": "DpadUp"})
	if got := stickDpadBits(m, 0, -1); got != 1<<coreif.ButtonDown {
		t.Errorf("stick up with Up/Down swapped = 0x%X, want 0x%X", got, uint32(1<<coreif.ButtonDown))
	}

	// A D-pad direction bound to Start: the stick presses Start.
	m = BuildMappingFromConfig(buttons, nil, map[string]string{"Up": "Select", "Start": "DpadUp"})
	if got := stickDpadBits(m, 0, -1); got != 1<<7 {
		t.Errorf("stick up with DpadUp bound to Start = 0x%X, want 0x%X", got, uint32(1<<7))
	}
}

func TestBuildMappingFromConfigOverrides(t *testing.T) {
	buttons := []coreif.Button{
		{Name: "A", ID: 4, DefaultKey: "J", DefaultPad: "A"},
		{Name: "B", ID: 5, DefaultKey: "K", DefaultPad: "B"},
	}

	kbOverrides := map[string]string{
		"Up": "ArrowUp",
		"A":  "Z",
	}
	padOverrides := map[string]string{
		"A": "Y",
	}

	m := BuildMappingFromConfig(buttons, kbOverrides, padOverrides)

	// Overridden d-pad
	if m.Keys[coreif.ButtonUp] != ebiten.KeyArrowUp {
		t.Error("expected d-pad up override = ArrowUp")
	}
	// Non-overridden d-pad stays default
	if m.Keys[coreif.ButtonDown] != ebiten.KeyS {
		t.Error("expected d-pad down = S (default)")
	}

	// Overridden adaptor button
	if m.Keys[4] != ebiten.KeyZ {
		t.Error("expected A button override = Z")
	}
	if m.Gamepad[4] != ebiten.StandardGamepadButtonRightTop {
		t.Error("expected A button pad override = Y (RightTop)")
	}

	// Non-overridden adaptor button stays default
	if m.Keys[5] != ebiten.KeyK {
		t.Error("expected B button = K (default)")
	}
	if m.Gamepad[5] != ebiten.StandardGamepadButtonRightRight {
		t.Error("expected B button pad = B (default)")
	}
}

func TestBuildMappingFromConfigReservedOverrideSkipped(t *testing.T) {
	buttons := []coreif.Button{
		{Name: "A", ID: 4, DefaultKey: "J", DefaultPad: "A"},
	}

	// Try to override with a reserved key
	kbOverrides := map[string]string{
		"A": "Escape",
	}

	m := BuildMappingFromConfig(buttons, kbOverrides, nil)

	// Reserved key override should be skipped entirely (no fallback to default)
	if _, ok := m.Keys[4]; ok {
		t.Error("reserved key override should result in no mapping for that button")
	}
}

func TestResolveKeyDisplay(t *testing.T) {
	overrides := map[string]string{
		"Up": "ArrowUp",
	}

	// Overridden
	if got := ResolveKeyDisplay("Up", "W", overrides); got != "ArrowUp" {
		t.Errorf("expected ArrowUp, got %q", got)
	}

	// Not overridden - falls back to default
	if got := ResolveKeyDisplay("Down", "S", overrides); got != "S" {
		t.Errorf("expected S, got %q", got)
	}

	// No default
	if got := ResolveKeyDisplay("Missing", "", nil); got != "" {
		t.Errorf("expected empty, got %q", got)
	}
}

func TestResolvePadDisplay(t *testing.T) {
	overrides := map[string]string{
		"A": "Y",
	}

	if got := ResolvePadDisplay("A", "A", overrides); got != "Y" {
		t.Errorf("expected Y, got %q", got)
	}

	if got := ResolvePadDisplay("B", "B", overrides); got != "B" {
		t.Errorf("expected B, got %q", got)
	}
}

func TestBuildPlayerMappings(t *testing.T) {
	systemInfo := coreif.SystemInfo{
		Buttons: []coreif.Button{
			{Name: "A", ID: 4, DefaultKey: "J", DefaultPad: "A"},
		},
	}
	input := &storage.InputConfig{
		P1Keyboard: map[string]string{"A": "Z"},
		Profiles: []storage.ControllerProfile{
			{ID: "p1", SDLID: "sdl1", Controller: "Pad", Name: "one", Bindings: map[string]string{"A": "Y"}},
			{ID: "p2", SDLID: "sdl1", Controller: "Pad", Name: "two", Bindings: map[string]string{"A": "X"}},
		},
		Players: []storage.PlayerConfig{{Profile: "p1"}, {Profile: "p2"}},
	}

	m := buildPlayerMappings(systemInfo, input)

	// Player 1: keyboard overrides + profile p1 pad bindings
	if m[0].Keys[4] != ebiten.KeyZ {
		t.Error("player 1 keyboard override not applied")
	}
	if m[0].Gamepad[4] != ebiten.StandardGamepadButtonRightTop {
		t.Error("player 1 profile binding not applied")
	}

	// Player 2: profile p2 pad bindings, no P1 keyboard overrides
	if m[1].Keys[4] != ebiten.KeyJ {
		t.Error("player 2 should use default keyboard mapping")
	}
	if m[1].Gamepad[4] != ebiten.StandardGamepadButtonRightLeft {
		t.Error("player 2 profile binding not applied")
	}

	// Unassigned player falls back to adaptor defaults
	input.Players[1].Profile = ""
	m = buildPlayerMappings(systemInfo, input)
	if m[1].Gamepad[4] != ebiten.StandardGamepadButtonRightBottom {
		t.Error("unassigned player should use default pad mapping")
	}
}

// TestConfigRulesAcceptCapturedNames tests that every name the binding
// screens can save passes the config rules, so a saved binding never makes
// the config invalid, and that reserved and unknown names fail.
func TestConfigRulesAcceptCapturedNames(t *testing.T) {
	rules := configRules()
	for key, name := range keyToName {
		if !IsReservedKey(key) && !rules.ValidKey(name) {
			t.Errorf("captured key name %q rejected", name)
		}
	}
	for _, name := range padToName {
		if !rules.ValidPad(name) {
			t.Errorf("captured pad name %q rejected", name)
		}
	}
	for key := range reservedKeys {
		if name, ok := KeyToName(key); ok && rules.ValidKey(name) {
			t.Errorf("reserved key name %q accepted", name)
		}
	}
	if rules.ValidKey("NoSuchKey") || rules.ValidPad("NoSuchButton") {
		t.Error("unknown name accepted")
	}
	if len(rules.Themes) == 0 {
		t.Error("no themes in rules")
	}
}
