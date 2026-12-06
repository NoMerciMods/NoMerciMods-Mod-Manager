package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// NX2navi's documented INI [mods] format uses pipe-separated folder names.
// Never write Longshot's mods.json or synthesize code-patch trust for this port.
type nxMods struct {
	path            string
	raw             []byte
	lines           []string
	newline         string
	order, disabled []string
	start, end      int
	indices         map[string]int
	present         bool
}

func readNXMods(t Target) (nxMods, error) {
	n := nxMods{path: filepath.Join(filepath.Dir(t.Exe), "nx2navi.ini"), newline: "\n", start: -1, end: -1, indices: map[string]int{}}
	other := filepath.Join(t.Root, "nx2navi.ini")
	if key(other) != key(n.path) && exists(other) {
		if exists(n.path) {
			return n, fmt.Errorf("Multiple NX2navi INI files; choose the exact installation")
		}
		n.path = other
	}
	if !exists(n.path) {
		return n, nil
	}
	if e := safeWithin(t.Root, n.path); e != nil {
		return n, e
	}
	b, e := smallRead(n.path)
	if e != nil {
		return n, e
	}
	if !utf8.Valid(b) || bytes.ContainsRune(b, 0) {
		return n, fmt.Errorf("Unrecognized NX2navi INI encoding; use its launcher")
	}
	n.raw = b
	n.present = true
	if bytes.Contains(b, []byte("\r\n")) {
		n.newline = "\r\n"
	}
	n.lines = strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	in := false
	for i, line := range n.lines {
		s := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			if in {
				n.end = i
				in = false
			}
			if strings.EqualFold(s, "[mods]") {
				if n.start >= 0 {
					return n, fmt.Errorf("Duplicate [mods] section")
				}
				n.start = i
				in = true
			}
			continue
		}
		if !in || s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, ";") {
			continue
		}
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "mods_order" && k != "mods_disabled" {
			continue
		}
		if _, ok = n.indices[k]; ok {
			return n, fmt.Errorf("Duplicate NX2navi mod setting")
		}
		n.indices[k] = i
		v = strings.TrimSpace(v)
		if strings.ContainsAny(v, "#,;") {
			return n, fmt.Errorf("Ambiguous NX2navi mod list; use native launcher to normalize it")
		}
		var names []string
		if v != "" {
			seen := map[string]bool{}
			for _, x := range strings.Split(v, "|") {
				x = strings.TrimSpace(x)
				if !validPart(x) || seen[strings.ToLower(x)] {
					return n, fmt.Errorf("Invalid NX2navi mod list")
				}
				seen[strings.ToLower(x)] = true
				names = append(names, x)
			}
		}
		if k == "mods_order" {
			n.order = names
		} else {
			n.disabled = names
		}
	}
	if in {
		n.end = len(n.lines)
		if n.end > 0 && n.lines[n.end-1] == "" {
			n.end--
		}
	}
	return n, nil
}
func (n nxMods) write(k string, names []string) error {
	for _, x := range names {
		if !validPart(x) || strings.ContainsAny(x, "#,;|") {
			return fmt.Errorf("Unsupported NX2navi mod name")
		}
	}
	line := k + " = " + strings.Join(names, "|")
	if i, ok := n.indices[k]; ok {
		n.lines[i] = line
	} else if n.start < 0 {
		if len(n.lines) > 0 && n.lines[len(n.lines)-1] != "" {
			n.lines = append(n.lines, "")
		}
		n.lines = append(n.lines, "[mods]", line, "")
	} else {
		n.lines = append(n.lines[:n.end], append([]string{line}, n.lines[n.end:]...)...)
	}
	if n.present {
		b, e := smallRead(n.path)
		if e != nil || !bytes.Equal(b, n.raw) {
			return fmt.Errorf("NX2navi settings changed; refresh and retry")
		}
	} else if exists(n.path) {
		return fmt.Errorf("NX2navi settings appeared; refresh and retry")
	}
	return atomicWrite(n.path, []byte(strings.Join(n.lines, n.newline)))
}
func (n nxMods) apply(ms []Mod) {
	disabled, rank := map[string]bool{}, map[string]int{}
	for _, s := range n.disabled {
		disabled[strings.ToLower(s)] = true
	}
	for i, s := range n.order {
		rank[strings.ToLower(s)] = i
	}
	for i := range ms {
		m := &ms[i]
		m.Enabled = !disabled[strings.ToLower(m.Rel)]
		if disabledName(m.Rel) || strings.ContainsAny(m.Rel, "#,;|") {
			m.Managed = false
		}
	}
	sort.SliceStable(ms, func(i, j int) bool {
		a, ok := rank[strings.ToLower(ms[i].Rel)]
		if !ok {
			a = len(rank)
		}
		b, ok := rank[strings.ToLower(ms[j].Rel)]
		if !ok {
			b = len(rank)
		}
		return a < b
	})
}
func nxToggle(t Target, m Mod) error {
	n, e := readNXMods(t)
	if e != nil {
		return e
	}
	var next []string
	for _, s := range n.disabled {
		if !strings.EqualFold(s, m.Rel) {
			next = append(next, s)
		}
	}
	if m.Enabled {
		next = append(next, m.Rel)
	}
	return n.write("mods_disabled", next)
}
func nxReorder(t Target, ms []Mod, idx, delta int) error {
	if delta != 1 && delta != -1 {
		return fmt.Errorf("Invalid move")
	}
	j := idx + delta
	if idx < 0 || j < 0 || idx >= len(ms) || j >= len(ms) {
		return fmt.Errorf("Select neighboring mods")
	}
	n, e := readNXMods(t)
	if e != nil {
		return e
	}
	latest, e := scan(t)
	if e != nil || len(latest) != len(ms) {
		return fmt.Errorf("Mod list changed; refresh")
	}
	names := []string{}
	seen := map[string]bool{}
	for i, m := range ms {
		if m.Rel != latest[i].Rel || m.Enabled != latest[i].Enabled || !m.Managed {
			return fmt.Errorf("Use native launcher for nested or code mods")
		}
		names = append(names, m.Rel)
		seen[strings.ToLower(m.Rel)] = true
	}
	names[idx], names[j] = names[j], names[idx]
	for _, x := range n.order {
		if !seen[strings.ToLower(x)] {
			names = append(names, x)
		}
	}
	return n.write("mods_order", names)
}
