// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

package apppkg

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var errBoom = errors.New("boom")

// TestValidators asserts both sides of the token and version guards.
func TestValidators(t *testing.T) {
	for _, s := range []string{"", strings.Repeat("a", 256), "a b", "a/b"} {
		if validToken(s) == nil {
			t.Errorf("validToken(%q) accepted", s)
		}
	}
	for _, s := range []string{"a", strings.Repeat("a", 255), "org.example-App_1"} {
		if err := validToken(s); err != nil {
			t.Errorf("validToken(%q): %v", s, err)
		}
	}
	for _, s := range []string{"", strings.Repeat("1", 33), "13a", "13 0"} {
		if validVersion(s) == nil {
			t.Errorf("validVersion(%q) accepted", s)
		}
	}
	for _, s := range []string{"1", "13.0", strings.Repeat("1", 32)} {
		if err := validVersion(s); err != nil {
			t.Errorf("validVersion(%q): %v", s, err)
		}
	}
}

// TestEarlyChecks: a bad OS version is refused before any work area exists, and
// distribution refuses it too when called on its own.
func TestEarlyChecks(t *testing.T) {
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 1)
	swap(t, &mkdirTemp, func(string, string) (string, error) { return "", errBoom })
	err := Build(Spec{Output: filepath.Join(dir, "x.pkg"), App: app, MinOSVersion: `13"`})
	if errors.Is(err, errBoom) || !errors.Is(err, ErrSpec) {
		t.Fatalf("err = %v, want the OS version refused first", err)
	}
	_, err = distribution(Spec{Title: "t", MinOSVersion: `1"`}, []distComponent{{Component: Component{Identifier: "a.b", Version: "1"}, File: "a.pkg"}}, resources{})
	if !errors.Is(err, ErrSpec) {
		t.Fatalf("distribution accepted a bad OS version: %v", err)
	}
	err = Build(Spec{Output: filepath.Join(dir, "x.pkg"), App: app})
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want the work area failure", err)
	}
}

func TestEvalSymlinksFailure(t *testing.T) {
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 1)
	swap(t, &evalSymlinks, func(string) (string, error) { return "", errBoom })
	err := Build(Spec{Output: filepath.Join(dir, "x.pkg"), App: app})
	if !errors.Is(err, errBoom) || !errors.Is(err, ErrSpec) {
		t.Fatalf("err = %v", err)
	}
}

func TestMissingAppIsNotExist(t *testing.T) {
	err := Build(Spec{Output: filepath.Join(t.TempDir(), "x.pkg"), App: filepath.Join(t.TempDir(), "nope.app")})
	if !errors.Is(err, fs.ErrNotExist) || !errors.Is(err, ErrSpec) {
		t.Fatalf("err = %v", err)
	}
}

func TestMissingOutputDirectory(t *testing.T) {
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 1)
	missing := filepath.Join(dir, "no", "such")
	err := Build(Spec{Output: filepath.Join(missing, "x.pkg"), App: app})
	var pe *fs.PathError
	if !errors.Is(err, fs.ErrNotExist) || !errors.As(err, &pe) || pe.Path != missing {
		t.Fatalf("err = %v, want the work area's mkdir to fail", err)
	}
}

func TestNoInfoPlistIsNotExist(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "No.app")
	if err := os.Mkdir(app, 0o755); err != nil {
		t.Fatal(err)
	}
	err := Build(Spec{Output: filepath.Join(dir, "x.pkg"), App: app})
	var pe *fs.PathError
	if !errors.Is(err, fs.ErrNotExist) || !errors.As(err, &pe) || pe.Op != "open" {
		t.Fatalf("err = %v, want the open of Info.plist to fail", err)
	}
}

func TestInfoPlistIsADirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directories open differently")
	}
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 1)
	p := filepath.Join(app, "Contents", "Info.plist")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	err := Build(Spec{Output: filepath.Join(dir, "x.pkg"), App: app})
	if !errors.Is(err, ErrSpec) || !strings.Contains(err.Error(), "read Info.plist") || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
}

func TestUnreadableDirectory(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions are not enforced here")
	}
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 1)
	locked := filepath.Join(app, "Contents", "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	err := Build(Spec{Output: filepath.Join(dir, "x.pkg"), App: app})
	if !errors.Is(err, ErrSpec) || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("err = %v", err)
	}
}

// swap replaces a seam for one test.
func swap[T any](t *testing.T, p *T, v T) {
	t.Helper()
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

func TestSeamFailures(t *testing.T) {
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 1)
	lic := writeFile(t, filepath.Join(dir, "l.txt"), "MIT")
	build := func() error {
		return Build(Spec{Output: filepath.Join(t.TempDir(), "x.pkg"), App: app, License: lic})
	}
	if err := build(); err != nil {
		t.Fatal(err)
	}

	t.Run("mkdir", func(t *testing.T) {
		swap(t, &osMkdir, func(string, os.FileMode) error { return errBoom })
		if err := build(); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("write resource", func(t *testing.T) {
		swap(t, &osWriteFile, func(string, []byte, os.FileMode) error { return errBoom })
		if err := build(); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("stat entry", func(t *testing.T) {
		swap(t, &entryInfo, func(fs.DirEntry) (fs.FileInfo, error) { return nil, errBoom })
		if err := build(); !errors.Is(err, errBoom) || !errors.Is(err, ErrSpec) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("create component", func(t *testing.T) {
		swap(t, &osCreate, func(p string) (*os.File, error) {
			if strings.HasSuffix(p, ".pkg") && !strings.HasSuffix(p, "out.pkg") {
				return nil, errBoom
			}
			return os.Create(p)
		})
		if err := build(); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("create product", func(t *testing.T) {
		swap(t, &osCreate, func(p string) (*os.File, error) {
			if strings.HasSuffix(p, "out.pkg") {
				return nil, errBoom
			}
			return os.Create(p)
		})
		if err := build(); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	// A file that was closed before use fails every write.
	closed := func(only string) func(string) (*os.File, error) {
		return func(p string) (*os.File, error) {
			f, err := os.Create(p)
			if err == nil && strings.HasSuffix(p, only) {
				_ = f.Close()
			}
			return f, err
		}
	}
	t.Run("write component", func(t *testing.T) {
		swap(t, &osCreate, func(p string) (*os.File, error) {
			if strings.HasSuffix(p, "out.pkg") {
				return os.Create(p)
			}
			return closed(".pkg")(p)
		})
		if err := build(); err == nil || !strings.Contains(err.Error(), "component") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("write product", func(t *testing.T) {
		swap(t, &osCreate, closed("out.pkg"))
		if err := build(); err == nil || !strings.Contains(err.Error(), "product") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestReadlinkFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	dir := t.TempDir()
	app := makeApp(t, dir, "Sample", "org.example.sample", 1)
	if err := os.Symlink("MacOS", filepath.Join(app, "Contents", "link")); err != nil {
		t.Fatal(err)
	}
	swap(t, &osReadlink, func(string) (string, error) { return "", errBoom })
	err := Build(Spec{Output: filepath.Join(dir, "x.pkg"), App: app})
	if !errors.Is(err, errBoom) || !errors.Is(err, ErrSpec) {
		t.Fatalf("err = %v", err)
	}
}
