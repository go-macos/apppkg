# Verification record

## Dependency decision: deploymenttheory/go-macos-pkg v0.7.3

Decision: depend on it (`pkg/flatpkg` only), pinned tag. Evaluated 2026-12-18
on macOS (arm64, Go 1.27.5).

Read: its README and source (`pkg/flatpkg/build.go`, `product.go`,
`package.go`, `xar/reader.go`); references: Apple Distribution XML
Reference, the xar TOC format, and `pkgbuild`/`productbuild` themselves as
the oracle on this Mac.

| Check | Result |
|---|---|
| `go test ./pkg/...` | all OK |
| `govulncheck ./pkg/...` | no vulnerability affecting the code (10 in unused modules) |
| Import graph of `pkg/flatpkg` | light: no viper, no notary, no Apple SDK |
| `pkgutil --check-signature`, `--payload-files`, `--expand-full` on its output | accepted |
| `installer -target CurrentUserHomeDirectory` on its synthesized package | succeeded, but into the system `/Applications`, no receipt at `/` : its Distribution has no `<domains>` element |
| PackageInfo vs `pkgbuild` on a sample | identical (`numberOfFiles`, `installKBytes`) |
| Reproducibility | same input, same SHA-256 with a fixed epoch; host xattr sidecars (`._*`) break it across hosts, so apppkg uses `XattrsNone` |
| Upstream fuzz targets | only `machoidentity` and `lzbitmap`; none for xar, bom, cpio, flatpkg, Distribution |
| Our fuzz of those parsers (30-40 s each, 16 workers) | 0 crashes: xar 1.29 M execs, ParseDistribution 6.7 M, bom 7.2 M, cpio 6.0 M, flatpkg.Open 35 execs (slow path unexplained) |

Gaps to contribute upstream: fuzz targets for the xar/bom/cpio/flatpkg
parsers, and a `<domains>` default for the synthesized Distribution.

Speed: `go run ./internal/perf -app X.app` runs apppkg against
`pkgbuild` + `productbuild` in interleaved single-core rounds and refuses to
measure above a 1-minute load of 8. It was not run when this was written (the
machine's load was above 60); allocations are exact under load:
`BenchmarkBuild` (8 MiB executable) 2812 allocs/op, 11.1 MB/op.

## Live installation

`internal/live` (also run by CI on macOS): build, `pkgutil
--check-signature` answers "no signature", `installer -pkg X -target
CurrentUserHomeDirectory` with no password, the app is under
`~/Applications` and not under `/Applications`, `pkgutil --pkgs --volume ~`
lists the receipt, then `pkgutil --forget` and removal.
