// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import "testing"

func TestUpgradeProgressUpdatesInPlace(t *testing.T) {
	s := NewUpgradeScreen(nil, nil, nil, nil)
	s.Build()
	status := s.statusLabel
	s.UpdateProgress("Moving files...", 0.25)
	if s.statusLabel != status {
		t.Fatal("progress update replaced the widgets")
	}
	if status.Label != "Moving files..." || s.percentLabel.Label != "25%" {
		t.Errorf("labels = %q, %q", status.Label, s.percentLabel.Label)
	}
	s.UpdateProgress("", 2)
	if status.Label != "Moving files..." || s.percentLabel.Label != "100%" {
		t.Errorf("empty status or fraction over 1: %q, %q", status.Label, s.percentLabel.Label)
	}
}

func TestUpgradeCancelOnce(t *testing.T) {
	cancels := 0
	s := NewUpgradeScreen(func() { cancels++ }, nil, nil, nil)
	s.Build()
	s.Cancel()
	s.Cancel()
	if cancels != 1 {
		t.Errorf("cancelled %d times, want 1", cancels)
	}
	if visible(s.cancelButton) || !visible(s.cancelingText) {
		t.Error("after cancel: want Canceling..., not the button")
	}
}

func TestUpgradeQuestionAndFailure(t *testing.T) {
	s := NewUpgradeScreen(nil, nil, nil, nil)
	s.SetQuestion("Artwork information could not be downloaded.", []string{"Retry", "Continue without artwork", "Quit"})
	if s.Build() == nil || s.mode != upgradeQuestion || len(s.choices) != 3 {
		t.Errorf("question mode = %d, choices %v", s.mode, s.choices)
	}
	// Cancel does nothing while a question shows
	s.Cancel()
	if s.cancelPending {
		t.Error("cancel pending while a question shows")
	}
	s.SetFailed()
	if s.Build() == nil || s.mode != upgradeFailed {
		t.Errorf("failed mode = %d", s.mode)
	}
	s.Reset()
	if s.mode != upgradeProgress || s.cancelPending || s.progress != 0 {
		t.Errorf("after Reset: mode %d, pending %v, progress %v", s.mode, s.cancelPending, s.progress)
	}
}
