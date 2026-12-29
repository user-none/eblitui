// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package widgets

import (
	"github.com/ebitenui/ebitenui/widget"
)

// ConfirmPress builds buttons that take two presses. The first press arms
// the button, which the next build shows as Confirm and its label in the
// primary style; the second press acts. Focus leaving the armed button
// disarms it. At most one button is armed, named by the key it was built
// with. The zero value has nothing armed.
type ConfirmPress struct {
	armed string
}

// pendingFocuser sets the focus target restored after a rebuild
type pendingFocuser interface {
	SetPendingFocus(key string)
}

// Button creates the button for key, which must not be empty and is unique
// among the buttons sharing c. key is also the button's focus key. Pressing
// it unarmed arms key, sets focus to it, and calls rebuild; a mouse click
// does not focus a button, and focus leaving the button is what disarms it.
// Pressing it armed disarms and calls onConfirm. Focus leaving it while
// armed disarms and calls rebuild.
func (c *ConfirmPress) Button(key, label string, padding int, focus pendingFocuser, rebuild, onConfirm func()) *widget.Button {
	onClick := func(*widget.ButtonClickedEventArgs) {
		if c.armed != key {
			c.armed = key
			focus.SetPendingFocus(key)
			rebuild()
			return
		}
		c.Disarm()
		onConfirm()
	}
	var btn *widget.Button
	if c.armed == key {
		btn = PrimaryTextButton(c.Label(key, label), padding, onClick)
	} else {
		btn = TextButton(c.Label(key, label), padding, onClick)
	}

	btn.GetWidget().FocusEvent.AddHandler(func(args interface{}) {
		// A press on a button fires a focus event with no widget, meaning
		// the press was outside any focusable widget; only this button
		// losing focus disarms
		if a, ok := args.(*widget.WidgetFocusEventArgs); !ok || a.Focused || a.Widget != btn || c.armed != key {
			return
		}
		c.Disarm()
		rebuild()
	})
	return btn
}

// Label returns the text of key's button: Confirm and label when armed,
// otherwise label
func (c *ConfirmPress) Label(key, label string) string {
	if c.armed == key {
		return "Confirm " + label
	}
	return label
}

// Disarm cancels a first press, reporting whether there was one
func (c *ConfirmPress) Disarm() bool {
	if c.armed == "" {
		return false
	}
	c.armed = ""
	return true
}
