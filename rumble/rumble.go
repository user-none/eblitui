// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package rumble parses and validates rumble files, which drive gamepad
// vibration from emulated game memory. FORMAT.md specifies the file
// format and its semantics.
package rumble

import "fmt"

// Parse parses and validates rumble file source. A file that declares
// variants is checked for every variant, and the returned ruleset holds
// every variant's declaration with the rest parsed for the first one;
// use it to select a variant (SelectVariant), then ParseVariant to get
// the ruleset for that variant. Address validation against a system's
// memory regions happens in NewEngine, when the ruleset is bound to a
// running system.
func Parse(src []byte) (*Ruleset, error) {
	rs, err := parseVariant(src, "")
	if err != nil {
		return nil, err
	}
	for i := 1; i < len(rs.Variants); i++ {
		if _, err := parseVariant(src, rs.Variants[i].Name); err != nil {
			return nil, err
		}
	}
	return rs, nil
}

// ParseVariant parses and validates rumble file source, as Parse does,
// and returns the ruleset for the named variant: the statements that
// apply to it, with per-variant const values resolved for it. variant
// must be one the file declares, or "" for a file that declares none.
func ParseVariant(src []byte, variant string) (*Ruleset, error) {
	first, err := Parse(src)
	if err != nil {
		return nil, err
	}
	if len(first.Variants) == 0 {
		if variant != "" {
			return nil, fmt.Errorf("variant %q: the file declares no variants", variant)
		}
		return first, nil
	}
	if variant == "" {
		return nil, fmt.Errorf("the file declares variants and none was named")
	}
	for _, v := range first.Variants {
		if v.Name == variant {
			return parseVariant(src, variant)
		}
	}
	return nil, fmt.Errorf("unknown variant %q", variant)
}

// parseVariant parses and validates src for one variant ("" for the
// first, or the file's only form when it declares none). Errors past the
// variant declarations name the variant when the file has more than one.
func parseVariant(src []byte, variant string) (*Ruleset, error) {
	rs, err := parseSource(src, variant)
	if err != nil {
		return nil, variantError(rs, variant, err)
	}
	// The variant declarations belong to the whole file, so their errors
	// are reported before any that belong to one variant.
	if err := validateVariants(rs.Variants); err != nil {
		return nil, err
	}
	if err := validateRuleset(rs); err != nil {
		return nil, variantError(rs, variant, err)
	}
	return rs, nil
}

// variantError prefixes err with the variant it was found in when the
// file declares more than one variant.
func variantError(rs *Ruleset, variant string, err error) error {
	if rs == nil || len(rs.Variants) < 2 {
		return err
	}
	if variant == "" {
		variant = rs.Variants[0].Name
	}
	return fmt.Errorf("variant %s: %w", variant, err)
}
