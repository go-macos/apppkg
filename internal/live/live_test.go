// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

// Package live holds the test that installs a package on a real Mac.
package live

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/go-macos/apppkg"
)

const plist = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>org.go-macos.apppkg.livetest</string>
<key>CFBundleShortVersionString</key><string>1.0.0</string>
<key>CFBundleName</key><string>ApppkgLiveTest</string>
</dict></plist>`

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

// TestLiveInstall installs a freshly built package for the current user only,
// with no administrator password, and checks the app and the receipt.
func TestLiveInstall(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("APPPKG_LIVE") != "1" {
		t.Skip("set APPPKG_LIVE=1 on macOS to install a package")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	app := filepath.Join(dir, "ApppkgLiveTest.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "MacOS", "x"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(dir, "live.pkg")
	if err := apppkg.Build(apppkg.Spec{Output: pkg, App: app}); err != nil {
		t.Fatal(err)
	}
	const id = "org.go-macos.apppkg.livetest"
	installed := filepath.Join(home, "Applications", "ApppkgLiveTest.app")
	t.Cleanup(func() {
		_ = exec.Command("pkgutil", "--forget", id, "--volume", home).Run()
		_ = os.RemoveAll(installed)
	})
	// An unsigned package makes --check-signature exit 1: that is the answer.
	if out, _ := exec.Command("pkgutil", "--check-signature", pkg).CombinedOutput(); !strings.Contains(string(out), "no signature") {
		t.Fatalf("unexpected --check-signature answer:\n%s", out)
	}
	run(t, "pkgutil", "--payload-files", pkg)
	run(t, "installer", "-pkg", pkg, "-target", "CurrentUserHomeDirectory")
	if _, err := os.Stat(filepath.Join(installed, "Contents", "Info.plist")); err != nil {
		t.Fatalf("app not installed under ~/Applications: %v", err)
	}
	if _, err := os.Stat("/Applications/ApppkgLiveTest.app"); err == nil {
		t.Fatal("app landed in the system /Applications")
	}
	if got := run(t, "pkgutil", "--pkgs", "--volume", home); !strings.Contains(got, id) {
		t.Fatalf("receipt %s not listed:\n%s", id, got)
	}
}
