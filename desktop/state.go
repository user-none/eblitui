// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

// AppState represents the current state of the application
type AppState int

const (
	// StateLibrary is the main library screen showing all games
	StateLibrary AppState = iota
	// StateDetail shows information about a selected game
	StateDetail
	// StateSettings shows application settings
	StateSettings
	// StateScanProgress shows ROM scanning progress
	StateScanProgress
	// StateCleanProgress shows Clean Library progress
	StateCleanProgress
	// StateError shows a startup error (corrupted config)
	StateError
	// StatePlaying is active gameplay
	StatePlaying
	// StateFilePicker shows the full-screen file and folder picker
	StateFilePicker
	// StateLoading shows a game being started, before it plays
	StateLoading
	// StateUpgrade shows the version 3 to 4 library upgrade at startup
	StateUpgrade
)

// String returns the string representation of the state
func (s AppState) String() string {
	switch s {
	case StateLibrary:
		return "Library"
	case StateDetail:
		return "Detail"
	case StateSettings:
		return "Settings"
	case StateScanProgress:
		return "ScanProgress"
	case StateCleanProgress:
		return "CleanProgress"
	case StateError:
		return "Error"
	case StatePlaying:
		return "Playing"
	case StateFilePicker:
		return "FilePicker"
	case StateLoading:
		return "Loading"
	case StateUpgrade:
		return "Upgrade"
	default:
		return "Unknown"
	}
}
