// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package cheats

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// codeDecoder decodes one code string format. ok is false when the code
// is not in the decoder's format. A code in the format that decodes to no
// ops, such as a master code, returns ok with nil ops and nil error.
type codeDecoder func(code string) (ops []Op, ok bool, err error)

// codeFormat is a code string format: its display name, its decoder,
// the byte order of the memory its addresses refer to, and how a code is
// normalized for the cheat ID.
type codeFormat struct {
	name      string
	decode    codeDecoder
	bigEndian bool
	// normalize returns a code the format decoded in the form it is
	// written in, so the ways a code can be typed have one code string
	// and one ID. When nil, the code string is kept as given and codeID
	// is used for the ID.
	normalize func(code string) string
}

// systemCodes is how a system's code strings are read: its formats, and
// how a code string is split into codes when each code can be recognized
// on its own.
type systemCodes struct {
	formats []codeFormat
	// split splits a code string into codes, each decoded by the first
	// format that recognizes it. When nil, the whole code string is
	// decoded by one format.
	split func(code string) []string
}

// systems lists the code formats of each system.
var systems = map[System]systemCodes{
	SystemSaturn: {
		formats: []codeFormat{{name: "Action Replay", decode: decodeSaturnAR, bigEndian: true}},
	},
	SystemMegaDrive: {
		formats: []codeFormat{
			{name: "Game Genie", decode: decodeMegaDriveGG, bigEndian: true, normalize: normalizeMegaDriveGG},
			{name: "Action Replay", decode: decodeMegaDriveAR, bigEndian: true, normalize: normalizeMegaDriveAR},
		},
		split: splitMegaDriveCodes,
	},
}

var errUnsupportedFormat = errors.New("unsupported code format")

// decodeCode decodes a code with the first of formats that recognizes it
// and returns that format.
func decodeCode(code string, formats []codeFormat) (codeFormat, []Op, error) {
	for _, f := range formats {
		if ops, ok, err := f.decode(code); ok {
			return f, ops, err
		}
	}
	return codeFormat{}, nil, errUnsupportedFormat
}

var (
	errNoCode = errors.New("no code")
	// errNoOps is returned for codes that decode to no ops: codes made
	// only of master codes, which are not supported.
	errNoOps = errors.New("code contains only master codes")
)

// ParseCode parses one cheat's code string, such as Action Replay codes
// separated by "+", spaces, or new lines. sys selects the decoders.
// coreBigEndian is the byte order of the core's memory; the ops are
// converted to it. The returned cheat has Code, ID and Formats set and no
// name. When every code's format normalizes codes, Code is the normalized
// codes joined by spaces and ID the same joined by "+"; otherwise Code is
// the code string as given and ID is codeID of it. When the code cannot
// be applied, the error gives the reason.
// Whether the core supports the ops' address spaces is checked separately
// (CheckSpaces).
func ParseCode(code string, sys System, coreBigEndian bool) (Cheat, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return Cheat{}, errNoCode
	}
	sc := systems[sys]
	parts := []string{code}
	if sc.split != nil {
		parts = sc.split(code)
	}
	if len(parts) == 0 {
		return Cheat{}, errUnsupportedFormat
	}

	var ops []Op
	var formats, normalized []string
	for _, part := range parts {
		f, partOps, err := decodeCode(part, sc.formats)
		if err == nil {
			err = toByteOrder(partOps, f.bigEndian, coreBigEndian)
		}
		if err != nil {
			if len(parts) > 1 {
				err = fmt.Errorf("%s: %w", part, err)
			}
			return Cheat{}, err
		}
		ops = append(ops, partOps...)
		if f.normalize != nil {
			normalized = append(normalized, f.normalize(part))
		}
		if !slices.Contains(formats, f.name) {
			formats = append(formats, f.name)
		}
	}
	if len(ops) == 0 {
		return Cheat{}, errNoOps
	}
	if len(normalized) == len(parts) {
		return Cheat{Code: strings.Join(normalized, " "), ID: strings.Join(normalized, "+"), Formats: formats, Ops: ops}, nil
	}
	return Cheat{Code: code, ID: codeID(code), Formats: formats, Ops: ops}, nil
}

// codeID normalizes a code string for use as a cheat ID: upper case with
// whitespace and "+" separators removed, so the same code written with
// different separators has the same ID.
func codeID(code string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '+' {
			return -1
		}
		return unicode.ToUpper(r)
	}, code)
}
