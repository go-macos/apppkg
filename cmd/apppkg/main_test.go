// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeApp(t *testing.T, dir string) string {
	t.Helper()
	app := filepath.Join(dir, "T.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	pl := `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>org.example.t</string><key>CFBundleShortVersionString</key><string>1.0</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(pl), 0o644); err != nil {
		t.Fatal(err)
	}
	return app
}

func run(args ...string) (string, string, error) {
	var o, e bytes.Buffer
	c := RootCmd()
	c.SetArgs(args)
	c.SetOut(&o)
	c.SetErr(&e)
	err := c.Execute()
	return o.String(), e.String(), err
}

func TestBuild(t *testing.T) {
	dir := t.TempDir()
	app := writeApp(t, dir)
	out := filepath.Join(dir, "t.pkg")
	so, _, err := run("-o", out, "--title", "Hello", app)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(so) != out {
		t.Errorf("stdout = %q", so)
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		t.Errorf("no output: %v", err)
	}
}

func TestErrors(t *testing.T) {
	dir := t.TempDir()
	app := writeApp(t, dir)
	for name, args := range map[string][]string{
		"no args":       {},
		"no output":     {app},
		"bad flag":      {"--nope", app},
		"missing app":   {"-o", filepath.Join(dir, "x.pkg"), filepath.Join(dir, "none.app")},
		"bad extension": {"-o", filepath.Join(dir, "y.pkg"), "--license", app, app},
	} {
		if _, _, err := run(args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestMainExit(t *testing.T) {
	code := -1
	osExit = func(c int) { code = c }
	defer func() { osExit = os.Exit }()
	old := os.Args
	os.Args = []string{"apppkg", "--nope"}
	defer func() { os.Args = old }()
	main()
	if code != 1 {
		t.Errorf("exit code = %d", code)
	}
}
