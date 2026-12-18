// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

package apppkg

import (
	"path/filepath"
	"testing"
)

// BenchmarkBuild packages an app with an 8 MiB executable. The reference is
// pkgbuild + productbuild on the same bundle (see VERIFY.md).
func BenchmarkBuild(b *testing.B) {
	dir := b.TempDir()
	app := makeApp(b, dir, "Bench", "org.example.bench", 8<<20)
	out := filepath.Join(dir, "b.pkg")
	b.ReportAllocs()
	b.SetBytes(8 << 20)
	for i := 0; i < b.N; i++ {
		if err := Build(Spec{Output: out, App: app}); err != nil {
			b.Fatal(err)
		}
	}
}
