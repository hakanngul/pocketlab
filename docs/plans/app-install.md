# Install apps from .apk / .ipa / .app / .zip

Status: in progress. Scope: Apps tab, CLI `install`, REST `/install-app`, MCP `install_app`.

## What exists

`AppInstaller.InstallApp(path)` is implemented per driver: Android (`adb install -r`, emulator and real device),
iOS device (zipconduit, `.ipa` or `.app`), iOS simulator (`simctl install`), remote node (uploads to the node).
The Apps tab accepts only `.apk`. A `.zip` is not understood anywhere and a simulator gets a raw simctl error for an `.ipa`.

## Rules (package kind x target)

| Package | Android (device / emulator) | iOS real device | iOS simulator |
|---|---|---|---|
| `.apk` | install | reject | reject |
| `.ipa` | reject | install | reject: an .ipa is a device (arm64) build; build the app for the simulator and give the `.app` |
| `.app` directory | reject | install if Info.plist is not simulator-only | install if built for iPhoneSimulator |
| `.zip` | exactly one `.apk` inside | one `.ipa`, or one `.app` (top level or `Payload/`) | one `.app` (top level or `Payload/`); `.ipa` inside is rejected |
| `.aab`, `.apks`, `.xapk` | rejected with a hint (out of scope) | - | - |

`.app` platform check reads `CFBundleSupportedPlatforms` from `Info.plist`: `iPhoneSimulator` is required for the
simulator, and a simulator-only `.app` is refused for a real device.

## Design

- New package `internal/appinstall`: `Prepare(path, Target) (Prepared, error)` resolves a path into something the driver can
  install (extracts a zip into a temp dir, picks the file, validates the platform) and returns a `Cleanup`.
- Called inside each driver's `InstallApp` (Android, iOS device, iOS simulator), so REST, CLI, MCP and DSL all share the rules.
  The remote-node driver is unchanged: it uploads the original file and the node's own driver applies the rules.
- Zip safety: reject absolute / `..` entries (zip-slip), skip symlinks, `__MACOSX` and `.DS_Store`, cap entry count and
  total extracted size, preserve file modes (the executable bit matters for `.app`).
- HTTP upload keeps the original extension (it was forced to `.apk` / `.ipa`), limited to `.apk .ipa .zip`.
- UI: file picker accepts `.apk,.ipa,.zip`, label "Install app...", client-side check against the selected device kind.
- CLI/MCP/docs wording updated.

## Steps

1. `internal/appinstall` + unit tests (matrix above, zip-slip, limits).
2. Wire into androiddrv, iosdrv, iossim; update their tests.
3. HTTP upload keeps extension.
4. Frontend, CLI usage, MCP description, docs/cli.md.
5. `go vet` + `go test ./...`.

## Out of scope / open

- Split Android bundles (`.aab`, `.apks`, `.xapk`) and `adb install-multiple`.
- Re-signing an `.ipa` for a device (separate backlog item "resign").
- Uploading an `.app` directory directly (zip it instead).
