# Build from source

This repository contains the Go program, tests, embedded GUI images and Windows icon resource. It has no third-party Go module dependencies. The controller PNGs are the actual build inputs. Unused historical artwork and generators are omitted; the build inputs are unchanged.

To reproduce the distributed unsigned v4.0.0 RC1 executable, use Go 1.23.2 from the repository root (PowerShell):

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:GOAMD64 = 'v1'
$env:CGO_ENABLED = '0'
go build -trimpath -buildvcs=false -ldflags='-H=windowsgui -s -w' -o NoMerciMods_Mod_Manager_v4.0.0-rc.1.exe .
Get-FileHash .\NoMerciMods_Mod_Manager_v4.0.0-rc.1.exe -Algorithm SHA256
```

The release was cross-compiled on Linux with the pinned toolchain and default Go build settings. Compare against SHA256SUMS.txt. Other Go versions or environments may produce different bytes. Go 1.23.2 is not a currently supported security release; use a supported patched toolchain for future builds, retest and regenerate checksums.

Run the cross-platform tests on Linux with `go test ./...` and `go test -race ./...`. Windows tests were compiled but not run in the release environment. Two optional Trainer fixture tests were skipped because their required archives were unavailable; see nightly_cheats_test.go and trainer_patch_test.go.

The release is unsigned. Source availability and checksums do not guarantee safety. No live Windows, antivirus, GameBanana or gameplay testing was performed in the release environment. No antivirus exclusions or bypasses are required or recommended. Only install trusted mods; archive validation is not a malware scanner. Review local diagnostic logs before sharing because they may contain local paths. Third-party rights remain with their respective owners. This publication does not assign a new redistribution license.
