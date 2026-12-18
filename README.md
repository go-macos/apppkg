# apppkg

Build a macOS installer package (`.pkg`) from an application bundle, in pure
Go, on any host (Linux CI included). The sibling of
[go-macos/appdmg](https://github.com/go-macos/appdmg), which builds the DMG.

The package opens in Installer.app with the usual steps: Introduction,
License (only if you give one), Destination, Installation Type, Installation,
Summary, and an optional watermark image.

- **No administrator password needed for "Install for me only"**: the
  Distribution declares `<domains enable_currentUserHome="true"
  enable_localSystem="true"/>`; installed for the current user the app lands in
  `~/Applications`, with a receipt under that home.
- **Reproducible**: fixed timestamps, owners and order, no host extended
  attributes; the same input gives the same SHA-256.
- **No install scripts**, by design (root scripts are attack surface). The
  package carries no `Scripts` entry.
- **Unsigned**. Signing needs an Apple Developer ID; this tool does not sign.
- Exact `installKBytes` in the PackageInfo and in the Distribution, so
  "This will take N MB of space" is right.
- One app: no Customize button (`customize="never"`). Several components:
  a choices outline with `title`, `description`, required and
  initially-deselected choices, and `customize="allow"`.
- Input bounds: entries, bytes, depth, resource sizes; symlinks leaving the
  bundle, absolute symlinks and special files are refused.

## Command line

```
go install github.com/go-macos/apppkg/cmd/apppkg@latest

apppkg -o Notchd.pkg --title Notchd --welcome welcome.html \
       --license LICENSE.txt --background watermark.png Notchd.app
```

Flags: `--output` (required), `--title`, `--identifier`, `--version`,
`--install-location` (default `/Applications`), `--welcome`, `--readme`,
`--license`, `--conclusion` (each `.html`, `.rtf` or `.txt`), `--background`
(`.png`, `.jpg`, `.tiff`, `.pdf`), `--background-alignment`,
`--host-architectures`, `--min-os-version`. Identifier and version default to
the bundle's `CFBundleIdentifier` and `CFBundleShortVersionString`.

## Library

```go
err := apppkg.Build(apppkg.Spec{
    Output:  "Notchd.pkg",
    App:     "Notchd.app",
    License: "LICENSE.txt",
})
```

`Spec.Components` takes several bundles (each with `Title`, `Description`,
`Required`, `Deselected`). `Spec.Limits` sets the input bounds.

## Built on

The xar, BOM, cpio and PackageInfo writers are
[deploymenttheory/go-macos-pkg](https://github.com/deploymenttheory/go-macos-pkg)
`pkg/flatpkg` (MIT), pinned at v0.7.3. apppkg adds the Distribution (with the
domains element go-macos-pkg's synthesized one lacks: without it
`installer -target CurrentUserHomeDirectory` installed into the system
`/Applications`), the resources, reproducibility settings and input limits.
The evaluation and its numbers are in [VERIFY.md](VERIFY.md).

## Verification

`internal/live` installs a built package for the current user on a real Mac
(`APPPKG_LIVE=1 go test ./internal/live`), checks `~/Applications`, the
receipt (`pkgutil --pkgs --volume ~`), then forgets and removes both. CI runs
it on macOS, plus the unit tests on Linux, macOS and Windows, the race
detector, the bomb tests under `GOMEMLIMIT` and `ulimit -v`, short fuzz runs
and `govulncheck`.

## License

MIT.
