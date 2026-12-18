// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

package apppkg

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/deploymenttheory/go-macos-pkg/pkg/flatpkg"
)

const infoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>%ID%</string>
<key>CFBundleShortVersionString</key><string>1.2.3</string>
<key>CFBundleName</key><string>%NAME%</string>
</dict></plist>`

// makeApp writes a small bundle and returns its path.
func makeApp(t testing.TB, dir, name, id string, payload int) string {
	t.Helper()
	app := filepath.Join(dir, name+".app")
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	pl := strings.NewReplacer("%ID%", id, "%NAME%", name).Replace(infoPlist)
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(pl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "MacOS", name), bytes.Repeat([]byte{0x5a}, payload), 0o755); err != nil {
		t.Fatal(err)
	}
	return app
}

func writeFile(t testing.TB, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readDist(t testing.TB, pkg string) (string, *flatpkg.Package) {
	t.Helper()
	p, err := flatpkg.Open(pkg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	b, err := p.ReadEntry("Distribution")
	if err != nil {
		t.Fatal(err)
	}
	return string(b), p
}

func TestBuildSingleApp(t *testing.T) {
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 5<<20)
	out := filepath.Join(dir, "s.pkg")
	if err := Build(Spec{Output: out, App: app}); err != nil {
		t.Fatal(err)
	}
	d, p := readDist(t, out)
	for _, want := range []string{
		`enable_currentUserHome="true"`, `enable_localSystem="true"`, `customize="never"`,
		`require-scripts="false"`, `<title>Sample</title>`, `version="1.2.3"`,
	} {
		if !strings.Contains(d, want) {
			t.Errorf("Distribution lacks %s:\n%s", want, d)
		}
	}
	for _, no := range []string{"<license", "<readme", "<welcome", "<conclusion", "<background"} {
		if strings.Contains(d, no) {
			t.Errorf("unexpected %s in Distribution", no)
		}
	}
	// installKBytes is exact: a 5 MiB payload is at least 5120 KiB.
	if len(p.Components) != 1 {
		t.Fatalf("components = %d", len(p.Components))
	}
	kb := p.Components[0].Info.Payload.InstallKBytes
	if kb < 5120 || kb > 5120+64 {
		t.Errorf("installKBytes = %d, want about 5120", kb)
	}
	if !strings.Contains(d, `installKBytes="`+itoa(kb)+`"`) {
		t.Errorf("pkg-ref installKBytes does not match PackageInfo %d:\n%s", kb, d)
	}
	// No install scripts, anywhere.
	for _, f := range p.XAR.Files() {
		if strings.HasSuffix(f.Path(), "Scripts") {
			t.Errorf("package carries %s", f.Path())
		}
	}
	if err := xml.Unmarshal([]byte(d), new(struct{ XMLName xml.Name })); err != nil {
		t.Errorf("Distribution is not well-formed: %v", err)
	}
}

func itoa(n int) string {
	var b [20]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			break
		}
	}
	return string(b[i:])
}

func TestReproducible(t *testing.T) {
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 1000)
	sum := func(name string) [32]byte {
		out := filepath.Join(dir, name)
		if err := Build(Spec{Output: out, App: app, License: writeFile(t, filepath.Join(dir, "l.txt"), "MIT")}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return sha256.Sum256(b)
	}
	if a, b := sum("a.pkg"), sum("b.pkg"); a != b {
		t.Fatal("same input gave different packages")
	}
}

func TestResourcesAndBackground(t *testing.T) {
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 10)
	out := filepath.Join(dir, "r.pkg")
	err := Build(Spec{
		Output: out, App: app,
		Welcome:           writeFile(t, filepath.Join(dir, "w.html"), "<p>hi</p>"),
		ReadMe:            writeFile(t, filepath.Join(dir, "r.txt"), "read"),
		License:           writeFile(t, filepath.Join(dir, "l.rtf"), "{\\rtf1 MIT}"),
		Conclusion:        writeFile(t, filepath.Join(dir, "c.html"), "<p>done</p>"),
		Background:        writeFile(t, filepath.Join(dir, "b.png"), "png"),
		HostArchitectures: "arm64,x86_64", MinOSVersion: "13.0",
	})
	if err != nil {
		t.Fatal(err)
	}
	d, p := readDist(t, out)
	for _, want := range []string{
		`<welcome file="welcome.html" mime-type="text/html"/>`,
		`<readme file="readme.txt" mime-type="text/plain"/>`,
		`<license file="license.rtf" mime-type="text/rtf"/>`,
		`<conclusion file="conclusion.html"`,
		`<background file="background.png" mime-type="image/png" alignment="bottomleft"`,
		`hostArchitectures="arm64,x86_64"`, `<os-version min="13.0"/>`,
	} {
		if !strings.Contains(d, want) {
			t.Errorf("Distribution lacks %s:\n%s", want, d)
		}
	}
	for _, f := range []string{"Resources/welcome.html", "Resources/license.rtf", "Resources/background.png"} {
		if p.XAR.Lookup(f) == nil {
			t.Errorf("archive lacks %s", f)
		}
	}
}

func TestSeveralComponents(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "m.pkg")
	err := Build(Spec{Output: out, Title: "Suite", Components: []Component{
		{App: makeApp(t, dir, "One", "org.example.one", 10), Required: true, Description: "core & <more>"},
		{App: makeApp(t, dir, "Two", "org.example.two", 10), Deselected: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	d, p := readDist(t, out)
	for _, want := range []string{
		`customize="allow"`, `<line choice="org.example.one"/>`, `enabled="false" selected="true"`,
		`start_selected="false"`, `description="core &amp; &lt;more&gt;"`,
	} {
		if !strings.Contains(d, want) {
			t.Errorf("Distribution lacks %s:\n%s", want, d)
		}
	}
	if len(p.Components) != 2 {
		t.Errorf("components = %d", len(p.Components))
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	good := makeApp(t, dir, "Good", "org.example.good", 10)
	out := func() string { return filepath.Join(t.TempDir(), "x.pkg") }
	big := makeApp(t, dir, "Big", "org.example.big", 4096)
	deep := makeApp(t, dir, "Deep", "org.example.deep", 1)
	d := filepath.Join(deep, "a", "b", "c", "d")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	many := makeApp(t, dir, "Many", "org.example.many", 1)
	for i := 0; i < 10; i++ {
		writeFile(t, filepath.Join(many, "Contents", "f"+itoa(i)), "x")
	}
	noPlist := filepath.Join(dir, "No.app")
	if err := os.MkdirAll(noPlist, 0o755); err != nil {
		t.Fatal(err)
	}
	huge := writeFile(t, filepath.Join(dir, "huge.txt"), strings.Repeat("x", 2000))

	cases := []struct {
		name string
		spec Spec
	}{
		{"no output", Spec{App: good}},
		{"no app", Spec{Output: out()}},
		{"not a directory", Spec{Output: out(), App: huge}},
		{"missing", Spec{Output: out(), App: filepath.Join(dir, "nope.app")}},
		{"no Info.plist", Spec{Output: out(), App: noPlist}},
		{"too many bytes", Spec{Output: out(), App: big, Limits: Limits{MaxBytes: 1000}}},
		{"too many files", Spec{Output: out(), App: many, Limits: Limits{MaxFiles: 5}}},
		{"too deep", Spec{Output: out(), App: deep, Limits: Limits{MaxDepth: 3}}},
		{"resource too big", Spec{Output: out(), App: good, License: huge, Limits: Limits{MaxResource: 1000}}},
		{"resource extension", Spec{Output: out(), App: good, License: writeFile(t, filepath.Join(dir, "l.exe"), "x")}},
		{"background extension", Spec{Output: out(), App: good, Background: huge}},
		{"bad alignment", Spec{Output: out(), App: good, Background: writeFile(t, filepath.Join(dir, "b.png"), "x"), BackgroundAlignment: "up"}},
		{"bad identifier", Spec{Output: out(), App: good, Identifier: `a"b`}},
		{"relative location", Spec{Output: out(), App: good, InstallLocation: "Applications"}},
		{"bad os version", Spec{Output: out(), App: good, MinOSVersion: `13"`}},
		{"bad arch", Spec{Output: out(), App: good, HostArchitectures: "z80"}},
		{"duplicate id", Spec{Output: out(), Components: []Component{{App: good}, {App: good}}}},
		{"app-only field on components", Spec{Output: out(), Identifier: "x.y", Components: []Component{{App: good}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Build(c.spec)
			if err == nil {
				t.Fatal("accepted")
			}
			if !errors.Is(err, ErrSpec) {
				t.Logf("non-ErrSpec refusal: %v", err)
			}
			if _, serr := os.Stat(c.spec.Output); serr == nil {
				t.Error("a refused build left an output")
			}
		})
	}
}

func TestSymlinkRefusals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	dir := t.TempDir()
	for name, target := range map[string]string{"abs": "/etc/passwd", "up": "../../../outside", "deep": "../../../../../../../../etc"} {
		app := makeApp(t, dir, "S"+name, "org.example.s"+name, 1)
		if err := os.Symlink(target, filepath.Join(app, "Contents", "link")); err != nil {
			t.Fatal(err)
		}
		if err := Build(Spec{Output: filepath.Join(dir, name+".pkg"), App: app}); !errors.Is(err, ErrSpec) {
			t.Errorf("%s: err = %v, want ErrSpec", name, err)
		}
	}
	// A symlink that stays inside is fine.
	app := makeApp(t, dir, "Ok", "org.example.ok", 1)
	if err := os.Symlink("MacOS", filepath.Join(app, "Contents", "link")); err != nil {
		t.Fatal(err)
	}
	if err := Build(Spec{Output: filepath.Join(dir, "ok.pkg"), App: app}); err != nil {
		t.Errorf("internal symlink refused: %v", err)
	}
}

func TestNoWorkAreaLeft(t *testing.T) {
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 10)
	out := t.TempDir()
	if err := Build(Spec{Output: filepath.Join(out, "a.pkg"), App: app}); err != nil {
		t.Fatal(err)
	}
	es, _ := os.ReadDir(out)
	if len(es) != 1 {
		t.Errorf("output directory holds %d entries, want 1", len(es))
	}
}

// TestSparseBomb: a bundle claiming far more bytes than the default limit is
// refused from file sizes alone, before anything is read or compressed.
func TestSparseBomb(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("NTFS files are not sparse by default")
	}
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 10)
	f, err := os.Create(filepath.Join(app, "Contents", "sparse"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(9 << 30); err != nil {
		t.Skipf("no sparse files here: %v", err)
	}
	_ = f.Close()
	if err := Build(Spec{Output: filepath.Join(dir, "x.pkg"), App: app}); !errors.Is(err, ErrSpec) {
		t.Fatalf("err = %v", err)
	}
}

func TestInfoPlistBomb(t *testing.T) {
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 10)
	// An Info.plist over the 4 MiB cap is refused before parsing.
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), bytes.Repeat([]byte(" "), 5<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Build(Spec{Output: filepath.Join(dir, "x.pkg"), App: app}); !errors.Is(err, ErrSpec) {
		t.Fatalf("err = %v", err)
	}
}
