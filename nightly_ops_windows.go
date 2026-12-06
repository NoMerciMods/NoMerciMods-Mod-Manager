package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func builderCommand(t directTarget, builder string, timeout time.Duration, args ...string) ([]byte, error) {
	ctx := context.Background()
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, builder, args...)
	cmd.Dir = filepath.Dir(builder)
	cmd.Env = gameEnv(os.Environ(), t)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var output builderLog
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	if ctx.Err() != nil {
		return output.Bytes(), fmt.Errorf("Longshot operation timed out: %w", ctx.Err())
	}
	return output.Bytes(), err
}
func importArchive(e entry, p string) error { return importArchiveVersion(e, p, "") }
func importArchiveVersion(e entry, p, version string) (errResult error) {
	if err := gameClosed(); err != nil {
		return err
	}
	t, err := targetFor(e, peGame)
	if err != nil {
		return err
	}
	// Do not touch existing mod files. Let the builder validate and register a single package.
	dir, err := os.MkdirTemp("", "nomercimods-import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	source := p
	native := strings.EqualFold(filepath.Ext(p), ".lsmod")
	// Validate both file types before invoking the builder. Use the selected file's name for root imports.
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	if !safeZipPart(base) {
		base = "Imported mod"
	}
	stage := filepath.Join(dir, base)
	if err = os.Mkdir(stage, 0700); err != nil {
		return err
	}
	if err = unpackArchive(p, stage); err != nil {
		return err
	}
	rr := modRoots(stage)
	if len(rr) != 1 {
		if len(rr) == 0 {
			return fmt.Errorf("No importable RomFS/ExeFS/cheat mod found. This may be an author-specific installer: open Mod Page and follow its Longshot instructions. No installer scripts were run.")
		}
		return fmt.Errorf("This archive contains %d variants. Extract the desired variant and ZIP only that mod, or use the author's separate downloads.", len(rr))
	}
	if err = checkNightlyCodeModules(rr[0]); err != nil {
		return err
	}
	if native && !regular(filepath.Join(stage, "mod.json")) {
		return fmt.Errorf("Invalid .lsmod: root mod.json missing")
	}
	if !native {
		source = rr[0]
		native = regular(filepath.Join(source, "mod.json"))
	}
	// Data cheats use the documented runtime mod root (HOS_MODS points to this
	// profile at direct launch). Do not invoke builder import or mark code dirty.
	var cheatFallbackErr error
	if cheatOnly(rr[0]) && runtimeCheatsSupported(e) {
		if _, _, cheatFallbackErr = inspectRuntimeCheats(rr[0], false); cheatFallbackErr == nil {
			_, err = installRuntimeCheats(e, rr[0], filepath.Base(p), version)
			return err
		}
	}
	// The Autoplayer has a known managed-profile patch package. Stage it directly.
	if autoplayerPatchManifest(rr[0]) {
		return stageAutoplayerPatch(e, rr[0])
	}
	// The current Trainer is a native IPS32 package, not a runtime cheat.
	if trainerPatchManifest(rr[0]) {
		return stageTrainerPatch(e, rr[0])
	}
	builder, err := builderFor(t, peGame)
	if err != nil {
		return err
	}
	raw, err := builderCommand(t, builder, 15*time.Second, "info", "--profile", t.ProfileDir, "--output", "json")
	if err != nil {
		return fmt.Errorf("Could not verify builder profile: %v\n%s", err, string(raw))
	}
	if err = verifyProfileInfo(raw, t.ProfileDir); err != nil {
		return err
	}
	code := dirExists(filepath.Join(rr[0], "exefs"))
	if code {
		if err = markCodeChange(e); err != nil {
			return fmt.Errorf("Cannot record rebuild requirement; no mod imported: %w", err)
		}
	}
	out, err := builderCommand(t, builder, 0, importArgs(t.ProfileDir, source, native)...)
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && missingModTooling(ee.ExitCode(), out) {
			if cheatFallbackErr != nil {
				return fmt.Errorf("Longshot builder has no mod tooling (125); direct cheat import rejected: %w", cheatFallbackErr)
			}
			if !native && !code {
				if _, fallbackErr := installLocalRomFSVersion(e, rr[0], filepath.Base(p), version); fallbackErr == nil {
					return nil
				} else {
					return fmt.Errorf("Longshot builder has no mod tooling; local RomFS import failed: %w", fallbackErr)
				}
			}
			return fmt.Errorf("%w: this Longshot builder does not include mod tooling (125). Import this code or native package using the official Longshot Launcher, then rebuild if required. No executable or trust settings were changed.", errPackageUnavailable)
		}
		return fmt.Errorf("Longshot import did not report success: %v\n%s", err, string(out))
	}

	return nil
}
func managedAction(e entry, m Mod, op string) error {
	if err := gameClosed(); err != nil {
		return err
	}
	t, err := targetFor(e, peGame)
	if err != nil {
		return err
	}
	if strings.EqualFold(m.NativeID, autoplayerID) && strings.Contains(m.Kind, "ExeFS") && dirExists(filepath.Join(e.Profile.ModsDirectory, m.Rel)) {
		return autoplayerPatchAction(e, m, op)
	}
	if strings.EqualFold(m.NativeID, trainerID) && strings.Contains(m.Kind, "ExeFS") {
		if op == "remove" {
			return removeTrainerPatch(e, m)
		}
		if op == "enable" || op == "disable" {
			return patchStateFallback(e, m, op)
		}
	}
	if m.Kind == runtimeCheatKind && m.LocalFallback {
		if err = validateLocalCheats(e, m); err != nil {
			return err
		}
		return localContentAction(e, m, op)
	}
	b, err := builderFor(t, peGame)
	if err != nil {
		return err
	}
	id := managedModID(e, m)
	if id == "" {
		return fmt.Errorf("Cannot verify installed mod ID")
	}
	raw, err := builderCommand(t, b, 15*time.Second, "info", "--profile", t.ProfileDir, "--output", "json")
	if err != nil {
		return fmt.Errorf("Profile check: %v %s", err, raw)
	}
	if err = verifyProfileInfo(raw, t.ProfileDir); err != nil {
		return err
	}
	if strings.Contains(m.Kind, "ExeFS") {
		if err = markCodeChange(e); err != nil {
			return err
		}
	}
	out, err := builderCommand(t, b, 0, "mod", op, id, "--profile", t.ProfileDir)
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && missingModTooling(ee.ExitCode(), out) {
			if m.Kind == "RomFS" {
				return localRomFSAction(e, m, op)
			}
			if strings.Contains(m.Kind, "ExeFS") && (op == "enable" || op == "disable") {
				return patchStateFallback(e, m, op)
			}
		}
		return fmt.Errorf("Longshot %s: %v %s", op, err, out)
	}
	return nil
}

func rebuildNightly(e entry) error {
	if err := gameClosed(); err != nil {
		return err
	}
	t, err := targetFor(e, peGame)
	if err != nil {
		return err
	}
	b, err := builderFor(t, peGame)
	if err != nil {
		return err
	}
	managerDiagnostic("Checking builder profile: " + t.ProfileID)
	raw, err := builderCommand(t, b, 30*time.Second, "info", "--profile", t.ProfileDir, "--output", "json")
	if err != nil {
		return fmt.Errorf("Builder profile check failed: %v %s", err, raw)
	}
	protocol, currentBefore, err := rebuildInfo(raw, t.ProfileDir)
	if err != nil {
		return err
	}
	if currentBefore {
		return recordVerifiedGameBuild(e)
	}
	managerDiagnostic("Rebuilding profile: " + t.ProfileID)
	out, err := builderCommand(t, b, 0, rebuildArgs(protocol, t.ProfileDir)...)
	if err != nil {
		return fmt.Errorf("Longshot rebuild failed: %v %s", err, tailOutput(out))
	}
	raw, err = builderCommand(t, b, 30*time.Second, "info", "--profile", t.ProfileDir, "--output", "json")
	if err != nil {
		return fmt.Errorf("Rebuild verification failed: %v %s", err, tailOutput(raw))
	}
	_, current, err := rebuildInfo(raw, t.ProfileDir)
	if err != nil {
		return err
	}
	if !current {
		return fmt.Errorf("Builder did not report a current build; game not started")
	}
	if _, err = targetFor(e, peGame); err != nil {
		return err
	}
	return recordVerifiedGameBuild(e)
}
func tailOutput(b []byte) string {
	if len(b) > 2500 {
		b = b[len(b)-2500:]
	}
	return string(b)
}
