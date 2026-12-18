// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/storage"
)

// SaveStateManager handles save state operations
type SaveStateManager struct {
	currentSlot  int
	gameID       string               // the library entry's key: its settings hold the slot
	loc          storage.SaveLocation // where the saves of the file being run are kept
	notification *Notification
}

// NewSaveStateManager creates a new save state manager
func NewSaveStateManager(notification *Notification) *SaveStateManager {
	return &SaveStateManager{
		currentSlot:  0,
		notification: notification,
	}
}

// SetGame sets the current game for save states: gameID is the library
// entry's key and loc where the saves of the file being run are kept
// (storage.GameEntry.SaveLocation). The last-used slot is restored from
// the entry's settings file.
func (m *SaveStateManager) SetGame(gameID string, loc storage.SaveLocation) {
	m.gameID = gameID
	m.loc = loc
	m.currentSlot = 0
	if gameID == "" {
		return
	}

	settings, err := storage.LoadGameSettings(gameID)
	if err != nil {
		log.Printf("Failed to load game settings for %s: %v", gameID, err)
		return
	}
	m.currentSlot = settings.SaveStates.Slot
}

// GetCurrentSlot returns the current save slot
func (m *SaveStateManager) GetCurrentSlot() int {
	return m.currentSlot
}

// NextSlot cycles to the next save slot
func (m *SaveStateManager) NextSlot() {
	m.currentSlot = (m.currentSlot + 1) % 10
	m.persistSlot()
	if m.notification != nil {
		m.notification.ShowShort(fmt.Sprintf("Slot %d", m.currentSlot))
	}
}

// PreviousSlot cycles to the previous save slot
func (m *SaveStateManager) PreviousSlot() {
	m.currentSlot--
	if m.currentSlot < 0 {
		m.currentSlot = 9
	}
	m.persistSlot()
	if m.notification != nil {
		m.notification.ShowShort(fmt.Sprintf("Slot %d", m.currentSlot))
	}
}

// persistSlot saves the current slot to the current game's settings file.
// The file is read first so its other settings are kept; a file that
// cannot be read is left untouched.
func (m *SaveStateManager) persistSlot() {
	if m.gameID == "" {
		return
	}
	settings, err := storage.LoadGameSettings(m.gameID)
	if err != nil {
		log.Printf("Failed to load game settings for %s: %v", m.gameID, err)
		return
	}
	settings.SaveStates.Slot = m.currentSlot
	if err := storage.SaveGameSettings(m.gameID, settings); err != nil {
		log.Printf("Failed to save game settings for %s: %v", m.gameID, err)
	}
}

// stateDir returns the folder the save states of the file being run are
// kept in, or an error when SetGame was given no location
func (m *SaveStateManager) stateDir() (string, error) {
	if m.loc.Dir == "" {
		return "", fmt.Errorf("no save location")
	}
	return m.loc.Dir, nil
}

// Save saves the current state to the current slot
func (m *SaveStateManager) Save(saveStater coreif.SaveStater) error {
	if m.gameID == "" {
		return fmt.Errorf("no game set")
	}

	saveDir, err := m.stateDir()
	if err != nil {
		return err
	}

	statePath := filepath.Join(saveDir, fmt.Sprintf("state-%d.state", m.currentSlot))

	// Serialize emulator state
	state, err := saveStater.Serialize()
	if err != nil {
		return fmt.Errorf("failed to serialize state: %w", err)
	}

	if err := storage.AtomicWriteFile(statePath, state); err != nil {
		return fmt.Errorf("failed to write state file: %w", err)
	}

	if m.notification != nil {
		m.notification.ShowShort(fmt.Sprintf("State saved to slot %d", m.currentSlot))
	}

	return nil
}

// Load loads the state from the current slot
func (m *SaveStateManager) Load(saveStater coreif.SaveStater) error {
	if m.gameID == "" {
		return fmt.Errorf("no game set")
	}

	saveDir, err := m.stateDir()
	if err != nil {
		return err
	}

	statePath := filepath.Join(saveDir, fmt.Sprintf("state-%d.state", m.currentSlot))

	// Check if state exists
	if _, err := os.Stat(statePath); os.IsNotExist(err) {
		if m.notification != nil {
			m.notification.ShowShort(fmt.Sprintf("No save in slot %d", m.currentSlot))
		}
		return fmt.Errorf("no save in slot %d", m.currentSlot)
	}

	state, err := os.ReadFile(statePath)
	if err != nil {
		return fmt.Errorf("failed to read state file: %w", err)
	}

	if err := saveStater.Deserialize(state); err != nil {
		return fmt.Errorf("failed to deserialize state: %w", err)
	}

	if m.notification != nil {
		m.notification.ShowShort("State loaded")
	}

	return nil
}

// SaveResume saves the resume state
func (m *SaveStateManager) SaveResume(saveStater coreif.SaveStater) error {
	if m.gameID == "" {
		return fmt.Errorf("no game set")
	}

	saveDir, err := m.stateDir()
	if err != nil {
		return err
	}

	statePath := filepath.Join(saveDir, "resume.state")

	state, err := saveStater.Serialize()
	if err != nil {
		return fmt.Errorf("failed to serialize state: %w", err)
	}

	return storage.AtomicWriteFile(statePath, state)
}

// ResumePath returns the path of the current game's resume state. The
// auto-save resolves it before writing in the background, so the write
// is not affected by a game change made meanwhile.
func (m *SaveStateManager) ResumePath() (string, error) {
	if m.gameID == "" {
		return "", fmt.Errorf("no game set")
	}

	saveDir, err := m.stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(saveDir, "resume.state"), nil
}

// LoadResume loads the resume state
func (m *SaveStateManager) LoadResume(saveStater coreif.SaveStater) error {
	if m.gameID == "" {
		return fmt.Errorf("no game set")
	}

	saveDir, err := m.stateDir()
	if err != nil {
		return err
	}

	statePath := filepath.Join(saveDir, "resume.state")

	state, err := os.ReadFile(statePath)
	if err != nil {
		return err
	}

	return saveStater.Deserialize(state)
}

// HasResumeState checks if a resume state exists
func (m *SaveStateManager) HasResumeState() bool {
	if m.gameID == "" {
		return false
	}

	saveDir, err := m.stateDir()
	if err != nil {
		return false
	}

	statePath := filepath.Join(saveDir, "resume.state")
	_, err = os.Stat(statePath)
	return err == nil
}

// SaveSRAM saves the battery save: the cartridge SRAM, or a disc system's
// internal memory
func (m *SaveStateManager) SaveSRAM(batterySaver coreif.BatterySaver) error {
	if m.gameID == "" {
		return fmt.Errorf("no game set")
	}

	if !batterySaver.HasSRAM() {
		return nil
	}

	if m.loc.SavePath == "" {
		return fmt.Errorf("no save location")
	}
	return storage.AtomicWriteFile(m.loc.SavePath, batterySaver.GetSRAM())
}

// LoadSRAM loads the battery save (see SaveSRAM)
func (m *SaveStateManager) LoadSRAM(batterySaver coreif.BatterySaver) error {
	if m.gameID == "" {
		return nil
	}

	if !batterySaver.HasSRAM() {
		return nil
	}

	if m.loc.SavePath == "" {
		return nil
	}

	data, err := os.ReadFile(m.loc.SavePath)
	if err != nil {
		return nil // No SRAM file is OK
	}

	batterySaver.SetSRAM(data)
	return nil
}
