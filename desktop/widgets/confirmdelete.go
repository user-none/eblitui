// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package widgets

import (
	"github.com/ebitenui/ebitenui/widget"
)

// deleteLabel is the text of an unarmed Delete button
const deleteLabel = "Delete"

// ConfirmDelete is a ConfirmPress whose buttons are Delete buttons. The
// zero value has nothing armed.
type ConfirmDelete struct {
	ConfirmPress
}

// Button creates the Delete button for key. See ConfirmPress.Button.
func (d *ConfirmDelete) Button(key string, padding int, focus pendingFocuser, rebuild, onConfirm func()) *widget.Button {
	return d.ConfirmPress.Button(key, deleteLabel, padding, focus, rebuild, onConfirm)
}

// Label returns the text of key's button: Confirm Delete when armed,
// otherwise Delete
func (d *ConfirmDelete) Label(key string) string {
	return d.ConfirmPress.Label(key, deleteLabel)
}
