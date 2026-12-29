package desktop

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/user-none/eblitui/desktop/storage"
)

// fakeSaveCore serializes to state and holds sram as its battery save.
type fakeSaveCore struct {
	state []byte
	sram  []byte
}

func (f fakeSaveCore) Serialize() ([]byte, error) { return f.state, nil }
func (f fakeSaveCore) Deserialize([]byte) error   { return nil }
func (f fakeSaveCore) HasSRAM() bool              { return true }
func (f fakeSaveCore) GetSRAM() []byte            { return f.sram }
func (f fakeSaveCore) SetSRAM([]byte)             {}

// TestSaveFilesWrittenWhole tests that state slots, the resume state and
// the battery save are written with their full contents and leave no temp
// file, replacing an existing file and a temp file left by an earlier
// failed write.
func TestSaveFilesWrittenWhole(t *testing.T) {
	useTempDataDir(t)
	dir, err := storage.GetGameSaveDir("T-1")
	if err != nil {
		t.Fatal(err)
	}
	m := NewSaveStateManager(nil)
	m.SetGame("T-1", storage.SaveLocation{Dir: dir, SavePath: filepath.Join(dir, "cart.srm")})
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"state-0.state", "resume.state", "cart.srm"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("old contents that are longer"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".tmp"), []byte("stale"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	core := fakeSaveCore{state: []byte("state"), sram: []byte("sram")}
	if err := m.Save(core); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := m.SaveResume(core); err != nil {
		t.Fatalf("SaveResume: %v", err)
	}
	if err := m.SaveSRAM(core); err != nil {
		t.Fatalf("SaveSRAM: %v", err)
	}

	want := map[string][]byte{"state-0.state": core.state, "resume.state": core.state, "cart.srm": core.sram}
	for name, data := range want {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got, data) {
			t.Errorf("%s = %q, want %q", name, got, data)
		}
		if _, err := os.Stat(filepath.Join(dir, name+".tmp")); !os.IsNotExist(err) {
			t.Errorf("%s.tmp left behind", name)
		}
	}
}

func TestNewSaveStateManager(t *testing.T) {
	m := NewSaveStateManager(nil)
	if m.GetCurrentSlot() != 0 {
		t.Errorf("initial slot should be 0, got %d", m.GetCurrentSlot())
	}
	if m.gameID != "" {
		t.Errorf("initial gameID should be empty, got %q", m.gameID)
	}
}

func TestNextSlot(t *testing.T) {
	m := NewSaveStateManager(nil)

	for i := 1; i <= 10; i++ {
		m.NextSlot()
		expected := i % 10
		if m.GetCurrentSlot() != expected {
			t.Errorf("after %d NextSlot calls, expected slot %d, got %d", i, expected, m.GetCurrentSlot())
		}
	}
}

func TestPreviousSlot(t *testing.T) {
	m := NewSaveStateManager(nil)

	// First PreviousSlot from 0 should wrap to 9
	m.PreviousSlot()
	if m.GetCurrentSlot() != 9 {
		t.Errorf("expected slot 9, got %d", m.GetCurrentSlot())
	}

	// Continue backwards
	expected := []int{8, 7, 6, 5, 4, 3, 2, 1, 0}
	for i, exp := range expected {
		m.PreviousSlot()
		if m.GetCurrentSlot() != exp {
			t.Errorf("step %d: expected slot %d, got %d", i, exp, m.GetCurrentSlot())
		}
	}
}

func TestNextPreviousSlotRoundTrip(t *testing.T) {
	m := NewSaveStateManager(nil)

	// Go forward 7 slots
	for i := 0; i < 7; i++ {
		m.NextSlot()
	}
	if m.GetCurrentSlot() != 7 {
		t.Fatalf("expected slot 7, got %d", m.GetCurrentSlot())
	}

	// Go backward 7 slots
	for i := 0; i < 7; i++ {
		m.PreviousSlot()
	}
	if m.GetCurrentSlot() != 0 {
		t.Errorf("expected slot 0 after round trip, got %d", m.GetCurrentSlot())
	}
}

// TestSelectSlot tests that a chosen slot is kept for the game's next run
// and that a slot out of range changes nothing
func TestSelectSlot(t *testing.T) {
	useTempDataDir(t)
	m := NewSaveStateManager(nil)
	m.SetGame("game", storage.SaveLocation{})
	m.SelectSlot(6)
	for _, slot := range []int{-1, saveSlots} {
		m.SelectSlot(slot)
		if m.GetCurrentSlot() != 6 {
			t.Errorf("slot = %d after selecting %d, want 6", m.GetCurrentSlot(), slot)
		}
	}
	next := NewSaveStateManager(nil)
	next.SetGame("game", storage.SaveLocation{})
	if next.GetCurrentSlot() != 6 {
		t.Errorf("slot = %d in the next run, want 6", next.GetCurrentSlot())
	}
}

// damagedCore cannot save its state or load any
type damagedCore struct{}

func (damagedCore) Serialize() ([]byte, error) { return nil, errors.New("no state") }
func (damagedCore) Deserialize([]byte) error   { return errors.New("damaged") }

// TestSaveStateMessages tests what is shown for each result of a save and a
// load
func TestSaveStateMessages(t *testing.T) {
	dir := t.TempDir()
	good := fakeSaveCore{state: []byte("state")}
	n := NewNotification()
	m := NewSaveStateManager(n)
	m.gameID, m.loc.Dir = "game", dir

	// A file where the folder should be, so that it cannot be written
	blocked := filepath.Join(dir, "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		dir  string
		run  func() error
		want string
		ok   bool
	}{
		{"load with no save", dir, func() error { return m.Load(good) }, "No save in slot 0", false},
		{"save", dir, func() error { return m.Save(good) }, "State saved to slot 0", true},
		{"load", dir, func() error { return m.Load(good) }, "State loaded", true},
		{"damaged state", dir, func() error { return m.Load(damagedCore{}) }, "Failed to load state", false},
		{"state not made", dir, func() error { return m.Save(damagedCore{}) }, "Failed to save state", false},
		{"file not written", blocked, func() error { return m.Save(good) }, "Failed to save state", false},
		{"no save location", "", func() error { return m.Save(good) }, "Failed to save state", false},
	}
	for _, tt := range tests {
		m.loc.Dir = tt.dir
		n.Clear()
		if err := tt.run(); (err == nil) != tt.ok {
			t.Errorf("%s: error %v", tt.name, err)
		}
		if n.message != tt.want {
			t.Errorf("%s: shows %q, want %q", tt.name, n.message, tt.want)
		}
	}
}

func TestSetGameInvalidSlot(t *testing.T) {
	useTempDataDir(t)
	for _, slot := range []int{-1, saveSlots, 99} {
		settings := &storage.GameSettingsFile{}
		settings.SaveStates.Slot = slot
		if err := storage.SaveGameSettings("game", settings); err != nil {
			t.Fatal(err)
		}
		m := NewSaveStateManager(nil)
		m.SetGame("game", storage.SaveLocation{})
		if m.GetCurrentSlot() != 0 {
			t.Errorf("slot = %d for %d in the settings, want 0", m.GetCurrentSlot(), slot)
		}
	}
}

func TestSetGameNoGameResetsSlot(t *testing.T) {
	m := NewSaveStateManager(nil)

	// Set to slot 3 first
	for i := 0; i < 3; i++ {
		m.NextSlot()
	}

	// SetGame with no game resets to 0 without reading any file
	m.SetGame("", storage.SaveLocation{})
	if m.GetCurrentSlot() != 0 {
		t.Errorf("expected slot 0 with no game, got %d", m.GetCurrentSlot())
	}
}

// TestSaveAtLocation tests that saves are kept at the location SetGame is
// given, the dump's own folder, while the slot comes from the entry's
// settings: another dump of the entry is not written, and a disc's battery
// save is the system save shared by the entry.
func TestSaveAtLocation(t *testing.T) {
	useTempDataDir(t)
	settings := &storage.GameSettingsFile{}
	settings.SaveStates.Slot = 4
	if err := storage.SaveGameSettings("game", settings); err != nil {
		t.Fatal(err)
	}
	entry := &storage.GameEntry{GameID: "game", Carts: []storage.GameCart{
		{ID: "T-1", CRC32: "11111111"},
		{ID: "T-1", CRC32: "22222222"},
	}}
	loc, err := entry.SaveLocation(false, 1)
	if err != nil {
		t.Fatal(err)
	}
	m := NewSaveStateManager(nil)
	m.SetGame("game", loc)
	if m.GetCurrentSlot() != 4 {
		t.Errorf("slot = %d, want the entry's slot 4", m.GetCurrentSlot())
	}
	core := fakeSaveCore{state: []byte("state"), sram: []byte("rev save")}
	if err := m.SaveSRAM(core); err != nil {
		t.Fatalf("SaveSRAM: %v", err)
	}
	if err := m.Save(core); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, err := os.ReadFile(loc.SavePath); err != nil || string(got) != "rev save" {
		t.Errorf("cart.srm = %q, %v; want the dump's save", got, err)
	}
	if _, err := os.Stat(filepath.Join(loc.Dir, "state-4.state")); err != nil {
		t.Errorf("slot 4 state: %v", err)
	}
	other, err := entry.SaveLocation(false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(other.Dir); !os.IsNotExist(err) {
		t.Errorf("other dump's folder written: %v", err)
	}

	discs := &storage.GameEntry{GameID: "game", Discs: []storage.GameDisc{
		{Index: 0, ID: "T-2", CRC32: "33333333"},
		{Index: 1, ID: "T-2", CRC32: "44444444"},
	}}
	loc1, err := discs.SaveLocation(true, 0)
	if err != nil {
		t.Fatal(err)
	}
	m.SetGame("game", loc1)
	if err := m.SaveSRAM(fakeSaveCore{sram: []byte("system")}); err != nil {
		t.Fatalf("SaveSRAM: %v", err)
	}
	loc2, err := discs.SaveLocation(true, 1)
	if err != nil {
		t.Fatal(err)
	}
	if loc2.SavePath != loc1.SavePath {
		t.Errorf("disc 2 save %q, want disc 1's %q", loc2.SavePath, loc1.SavePath)
	}
	if got, err := os.ReadFile(loc2.SavePath); err != nil || string(got) != "system" {
		t.Errorf("system.srm = %q, %v; want the shared save", got, err)
	}
}

// TestSaveWithoutLocation tests that a game set without a save location
// reports errors instead of writing anywhere
func TestSaveWithoutLocation(t *testing.T) {
	useTempDataDir(t)
	m := NewSaveStateManager(nil)
	m.SetGame("game", storage.SaveLocation{})
	core := fakeSaveCore{state: []byte("state"), sram: []byte("sram")}
	if err := m.Save(core); err == nil {
		t.Error("Save without a location succeeded")
	}
	if err := m.SaveSRAM(core); err == nil {
		t.Error("SaveSRAM without a location succeeded")
	}
	if m.HasResumeState() {
		t.Error("resume state reported without a location")
	}
}

func TestNextSlotNilNotification(t *testing.T) {
	m := NewSaveStateManager(nil)
	// Should not panic
	m.NextSlot()
	m.NextSlot()
}

func TestPreviousSlotNilNotification(t *testing.T) {
	m := NewSaveStateManager(nil)
	// Should not panic
	m.PreviousSlot()
	m.PreviousSlot()
}

func TestHasResumeStateNoGame(t *testing.T) {
	m := NewSaveStateManager(nil)
	if m.HasResumeState() {
		t.Error("should not have resume state with no game set")
	}
}

func TestPersistSlotNoGame(t *testing.T) {
	m := NewSaveStateManager(nil)
	// persistSlot with empty gameID does nothing and writes no file
	m.persistSlot()
}
