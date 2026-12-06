package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

type emulatorLaunch struct{ Exe, Game, Mode string }

func (e emulatorLaunch) args() ([]string, error) {
	if !filepath.IsAbs(e.Exe) || !strings.EqualFold(filepath.Ext(e.Exe), ".exe") || !regular(e.Exe) {
		return nil, fmt.Errorf("Select a valid emulator executable")
	}
	if !filepath.IsAbs(e.Game) || !regular(e.Game) {
		return nil, fmt.Errorf("Select your Ocarina of Time game file")
	}
	switch strings.ToLower(filepath.Ext(e.Game)) {
	case ".xci", ".nsp", ".nup", ".nca", ".nro":
	default:
		return nil, fmt.Errorf("Unsupported game file extension")
	}
	switch e.Mode {
	case "file":
		return []string{e.Game}, nil
	case "-g":
		return []string{"-g", e.Game}, nil
	default:
		return nil, fmt.Errorf("Select a launch argument format")
	}
}
