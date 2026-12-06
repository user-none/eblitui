// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package coreif

// CartridgeInfo holds the cartridge-derived facts the UI needs to key a
// game and resolve metadata. It contains only values read from the ROM
// itself.
type CartridgeInfo struct {
	// ProductNumber is the cartridge's product number (serial) from the
	// ROM header. The UI uses it as the library key and metadata key.
	ProductNumber string
}

// CartridgeIdentifier is an optional interface a CoreFactory may
// implement so the UI can derive a cartridge's identifying information
// from its ROM data without instantiating an emulator.
type CartridgeIdentifier interface {
	// CartridgeInfo returns the cartridge's derived information and true
	// when it can be read.
	CartridgeInfo(rom []byte) (info CartridgeInfo, ok bool)
}
