// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package rumble

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// variantWord is one word of a variant statement: a bare word, a quoted
// string, or a comma.
type variantWord struct {
	text   string
	comma  bool
	quoted bool
	line   int
}

// variantWords splits a variant statement into words. Game IDs may hold
// spaces, commas, and dashes, which the statement lexer does not accept,
// so a variant statement is read here instead. A double-quoted string is
// one word; a bare word runs to the next space, comma, or quote.
func variantWords(st statement) ([]variantWord, error) {
	var out []variantWord
	for _, seg := range st.segs {
		s := seg.text
		for i := 0; i < len(s); i++ {
			if s[i] >= 0x80 {
				return nil, fmt.Errorf("line %d: non-ASCII byte in variant statement", seg.line)
			}
		}
		for i := 0; i < len(s); {
			switch c := s[i]; {
			case c == ' ' || c == '\t':
				i++
			case c == ',':
				out = append(out, variantWord{text: ",", comma: true, line: seg.line})
				i++
			case c == '"':
				end := strings.IndexByte(s[i+1:], '"')
				if end < 0 {
					return nil, fmt.Errorf("line %d: unterminated quoted string", seg.line)
				}
				out = append(out, variantWord{text: s[i+1 : i+1+end], quoted: true, line: seg.line})
				i += end + 2
			default:
				j := i
				for j < len(s) && s[j] != ' ' && s[j] != '\t' && s[j] != ',' && s[j] != '"' {
					j++
				}
				out = append(out, variantWord{text: s[i:j], line: seg.line})
				i = j
			}
		}
	}
	return out, nil
}

// variantFilters are the filter keywords a variant statement accepts.
var variantFilters = map[string]bool{"ids": true, "crc32": true, "disc": true}

// parseVariantStatement parses
// "variant <name> [ids <id>, ...] [crc32 <hex>, ...] [disc <n>, ...]".
// Filter values are checked by the validator.
func parseVariantStatement(st statement) (Variant, error) {
	words, err := variantWords(st)
	if err != nil {
		return Variant{}, err
	}
	if len(words) < 2 || words[1].comma || words[1].quoted {
		return Variant{}, fmt.Errorf("line %d: expected variant name", st.line)
	}
	v := Variant{Name: words[1].text, Line: st.line}
	seen := map[string]bool{}
	i := 2
	for i < len(words) {
		kw := words[i]
		if kw.comma || kw.quoted || !variantFilters[kw.text] {
			return Variant{}, fmt.Errorf("line %d: expected ids, crc32, or disc in variant %q, found %q", kw.line, v.Name, kw.text)
		}
		if seen[kw.text] {
			return Variant{}, fmt.Errorf("line %d: duplicate %s in variant %q", kw.line, kw.text, v.Name)
		}
		seen[kw.text] = true
		i++
		for {
			if i >= len(words) || words[i].comma || (!words[i].quoted && variantFilters[words[i].text]) {
				return Variant{}, fmt.Errorf("line %d: expected a value after %s in variant %q", kw.line, kw.text, v.Name)
			}
			val := words[i]
			switch kw.text {
			case "ids":
				v.IDs = append(v.IDs, val.text)
			case "crc32":
				v.CRC32 = append(v.CRC32, val.text)
			case "disc":
				n, err := strconv.Atoi(val.text)
				if err != nil || val.quoted {
					return Variant{}, fmt.Errorf("line %d: disc %q in variant %q is not a number", val.line, val.text, v.Name)
				}
				v.Discs = append(v.Discs, n)
			}
			i++
			if i < len(words) && words[i].comma {
				i++
				continue
			}
			break
		}
	}
	return v, nil
}

// splitOnly removes a statement's trailing "only <variant>, ..." clause
// and returns the remaining tokens and the variants it lists, nil when
// there is no clause. Every listed variant must be declared, once.
func splitOnly(toks []token, declared map[string]bool) ([]token, []string, error) {
	at := slices.IndexFunc(toks, func(t token) bool { return t.kind == tokIdent && t.text == "only" })
	if at < 0 {
		return toks, nil, nil
	}
	kw := toks[at]
	var names []string
	rest := toks[at+1:]
	for i := 0; ; i += 2 {
		if i >= len(rest) || rest[i].kind != tokIdent || keywords[rest[i].text] {
			return nil, nil, fmt.Errorf("line %d: expected a variant name after only", kw.line)
		}
		name := rest[i].text
		if !declared[name] {
			return nil, nil, fmt.Errorf("line %d: only names unknown variant %q", rest[i].line, name)
		}
		if slices.Contains(names, name) {
			return nil, nil, fmt.Errorf("line %d: only lists variant %q twice", rest[i].line, name)
		}
		names = append(names, name)
		if i+1 >= len(rest) {
			break
		}
		if rest[i+1].kind != tokComma {
			return nil, nil, fmt.Errorf("line %d: unexpected %q after only, which ends the statement", rest[i+1].line, rest[i+1].text)
		}
	}
	return toks[:at], names, nil
}

// level ranks a variant for selection: 2 with a crc32 filter, 1 with
// only an ids filter, 0 with neither.
func (v *Variant) level() int {
	switch {
	case len(v.CRC32) > 0:
		return 2
	case len(v.IDs) > 0:
		return 1
	}
	return 0
}

// matches reports whether every filter of v lists the build's value.
func (v *Variant) matches(id, crc string, disc int) bool {
	if len(v.IDs) > 0 && !slices.Contains(v.IDs, id) {
		return false
	}
	if len(v.CRC32) > 0 && !slices.ContainsFunc(v.CRC32, func(c string) bool { return strings.EqualFold(c, crc) }) {
		return false
	}
	if len(v.Discs) > 0 && !slices.Contains(v.Discs, disc) {
		return false
	}
	return true
}

// SelectVariant returns the variant for a build with game ID id, CRC-32
// crc, and 1-based disc number disc (0 for a cartridge): of the variants
// that match it, the one with a crc32 filter, else one with an ids
// filter, else one with neither, a variant with a disc filter winning
// at the same level. A file with no variants returns "" and true, since
// it applies to every build. ok is false when no variant matches: the
// file does not support the build.
func (rs *Ruleset) SelectVariant(id, crc string, disc int) (name string, ok bool) {
	if len(rs.Variants) == 0 {
		return "", true
	}
	best := -1
	for i := range rs.Variants {
		v := &rs.Variants[i]
		if !v.matches(id, crc, disc) {
			continue
		}
		if best < 0 || variantRank(v) > variantRank(&rs.Variants[best]) {
			best = i
		}
	}
	if best < 0 {
		return "", false
	}
	return rs.Variants[best].Name, true
}

// variantRank orders matching variants: level first, a disc filter
// breaking a tie.
func variantRank(v *Variant) int {
	r := v.level() * 2
	if len(v.Discs) > 0 {
		r++
	}
	return r
}

// overlaps reports whether two filter lists can both match one value:
// either is empty, or they share a value.
func overlaps[T comparable](a, b []T) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	for _, x := range a {
		if slices.Contains(b, x) {
			return true
		}
	}
	return false
}

// validateVariants checks the declared variants: valid unique names,
// well formed filter values, and no two variants that could tie for one
// build (same rank with filters that can all match the same build).
func validateVariants(vs []Variant) error {
	for i := range vs {
		v := &vs[i]
		if err := checkName(v.Name, v.Line, "variant"); err != nil {
			return err
		}
		for j := range i {
			if vs[j].Name == v.Name {
				return errf(v.Line, "duplicate variant %q", v.Name)
			}
		}
		for k, id := range v.IDs {
			if strings.TrimSpace(id) == "" {
				return errf(v.Line, "variant %q has an empty id", v.Name)
			}
			if slices.Contains(v.IDs[:k], id) {
				return errf(v.Line, "variant %q lists id %q twice", v.Name, id)
			}
		}
		for k, c := range v.CRC32 {
			if !isCRC32(c) {
				return errf(v.Line, "variant %q crc32 %q must be 8 lower case hex digits", v.Name, c)
			}
			if slices.Contains(v.CRC32[:k], c) {
				return errf(v.Line, "variant %q lists crc32 %s twice", v.Name, c)
			}
		}
		for k, d := range v.Discs {
			if d < 1 || d > 0xFF {
				return errf(v.Line, "variant %q disc %d must be 1 to 255", v.Name, d)
			}
			if slices.Contains(v.Discs[:k], d) {
				return errf(v.Line, "variant %q lists disc %d twice", v.Name, d)
			}
		}
		for j := range i {
			o := &vs[j]
			if variantRank(o) == variantRank(v) && overlaps(o.IDs, v.IDs) &&
				overlaps(o.CRC32, v.CRC32) && overlaps(o.Discs, v.Discs) {
				return errf(v.Line, "variants %q and %q can both be selected for the same build", o.Name, v.Name)
			}
		}
	}
	return nil
}

// isCRC32 reports whether s is 8 lower case hex digits.
func isCRC32(s string) bool {
	if len(s) != 8 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !isDigit(c) && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
