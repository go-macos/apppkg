// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

// Package apppkg builds a macOS installer package (a product archive, ".pkg")
// from application bundles, in pure Go, on any host. The package opens in
// Installer.app with the usual Introduction, License, Destination,
// Installation Type, Installation and Summary steps.
//
// The output is reproducible (same input, same bytes), carries no install
// scripts, and is unsigned. It is the sibling of github.com/go-macos/appdmg.
//
// The package archive is written by github.com/deploymenttheory/go-macos-pkg
// (pkg/flatpkg); apppkg adds the Distribution, the resources and the input
// limits.
package apppkg

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/deploymenttheory/go-macos-pkg/pkg/flatpkg"
	"howett.net/plist"
)

// Limits bound what Build accepts from the input tree. A zero field takes the
// default.
type Limits struct {
	MaxFiles    int   // entries per component; default 200000
	MaxBytes    int64 // payload bytes per component; default 8 GiB
	MaxDepth    int   // directory depth; default 64
	MaxResource int64 // bytes per resource file; default 16 MiB
}

const (
	defaultMaxFiles    = 200000
	defaultMaxBytes    = int64(8) << 30
	defaultMaxDepth    = 64
	defaultMaxResource = int64(16) << 20
)

func (l Limits) withDefaults() Limits {
	if l.MaxFiles <= 0 {
		l.MaxFiles = defaultMaxFiles
	}
	if l.MaxBytes <= 0 {
		l.MaxBytes = defaultMaxBytes
	}
	if l.MaxDepth <= 0 {
		l.MaxDepth = defaultMaxDepth
	}
	if l.MaxResource <= 0 {
		l.MaxResource = defaultMaxResource
	}
	return l
}

// Component is one application bundle to install.
type Component struct {
	// App is the path of the .app bundle (a directory).
	App string
	// Identifier is the package identifier (reverse-DNS). Empty takes the
	// bundle's CFBundleIdentifier.
	Identifier string
	// Version is the package version. Empty takes CFBundleShortVersionString.
	Version string
	// InstallLocation is the directory the bundle is installed into.
	// Default /Applications. For a per-user installation Installer maps it
	// under the user's home.
	InstallLocation string
	// Title and Description label the choice in the Customize pane; they
	// are used only when the package has several components. Title
	// defaults to the bundle name.
	Title       string
	Description string
	// Required makes the choice impossible to deselect.
	Required bool
	// Deselected starts the choice unticked (Customize pane only).
	Deselected bool
}

// Spec describes one product archive.
type Spec struct {
	// Output is the .pkg file to write.
	Output string
	// App is the shorthand for a single component; Components adds more.
	App        string
	Components []Component

	// Title is the installer window title. Default: the first bundle's name.
	Title string
	// Identifier and Version of the single component, when App is used.
	Identifier string
	Version    string
	// InstallLocation of the single component, when App is used.
	InstallLocation string

	// Welcome, ReadMe, License, Conclusion are resource files (.html, .htm,
	// .rtf or .txt). Each is optional: the matching Installer step is shown
	// only when the file is given (Conclusion's absence leaves Installer's
	// stock "The installation was successful.").
	Welcome    string
	ReadMe     string
	License    string
	Conclusion string
	// Background is the watermark image (.png, .jpg, .tiff or .pdf),
	// optional.
	Background string
	// BackgroundAlignment is one of the Distribution alignment values;
	// default "bottomleft".
	BackgroundAlignment string

	// HostArchitectures, when set (for example "arm64,x86_64"), restricts
	// the architectures the package installs on.
	HostArchitectures string
	// MinOSVersion, when set (for example "13.0"), refuses older systems.
	MinOSVersion string

	// Epoch fixes every timestamp of the output. Default 2001-01-01 UTC.
	Epoch time.Time

	Limits Limits
}

// ErrSpec reports an invalid Spec or input tree.
var ErrSpec = errors.New("apppkg: invalid input")

func specErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrSpec, fmt.Sprintf(format, a...))
}

// specWrap is specErr that keeps the cause reachable with errors.Is.
func specWrap(cause error, format string, a ...any) error {
	return fmt.Errorf("%w: %s: %w", ErrSpec, fmt.Sprintf(format, a...), cause)
}

// File-system seams: tests replace them to reach failures that a real
// directory cannot produce (a file vanishing mid-walk, a work area that cannot
// be created).
var (
	osMkdir     = os.Mkdir
	osCreate    = os.Create
	osWriteFile = os.WriteFile
	osReadlink  = os.Readlink
	entryInfo   = func(d fs.DirEntry) (fs.FileInfo, error) { return d.Info() }
)

// defaultEpoch is 2001-01-01T00:00:00Z, Apple's reference date.
var defaultEpoch = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)

type bundleInfo struct {
	ID, Version, Name string
}

func readBundleInfo(app string) (bundleInfo, error) {
	b, err := readLimited(filepath.Join(app, "Contents", "Info.plist"), 4<<20)
	if err != nil {
		return bundleInfo{}, specWrap(err, "%s: read Info.plist", app)
	}
	var m struct {
		ID      string `plist:"CFBundleIdentifier"`
		Version string `plist:"CFBundleShortVersionString"`
		Name    string `plist:"CFBundleName"`
	}
	if _, err := plist.Unmarshal(b, &m); err != nil {
		return bundleInfo{}, specWrap(err, "%s: parse Info.plist", app)
	}
	name := m.Name
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(app), ".app")
	}
	return bundleInfo{ID: m.ID, Version: m.Version, Name: name}, nil
}

func readLimited(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%s: larger than %d bytes", path, max)
	}
	return b, nil
}

// checkTree refuses a bundle that is not a plain directory tree within the
// limits: no special files, no symlink leaving the bundle, bounded size, count
// and depth.
func checkTree(app string, lim Limits) error {
	st, err := os.Lstat(app)
	if err != nil {
		return specWrap(err, "%s", app)
	}
	if !st.IsDir() {
		return specErr("%s is not a directory", app)
	}
	// Lstat just succeeded, so the path resolves; "" (on a race) makes every
	// symlink look like it leaves the bundle, which refuses.
	root, _ := filepath.EvalSymlinks(app)
	var files int
	var bytes int64
	return filepath.WalkDir(app, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return specWrap(err, "walk %s", app)
		}
		files++
		if files > lim.MaxFiles {
			return specErr("%s: more than %d entries", app, lim.MaxFiles)
		}
		rel, _ := filepath.Rel(app, p)
		if rel != "." && strings.Count(rel, string(filepath.Separator)) >= lim.MaxDepth {
			return specErr("%s: deeper than %d levels", app, lim.MaxDepth)
		}
		switch t := d.Type(); {
		case t.IsDir():
		case t.IsRegular():
			info, err := entryInfo(d)
			if err != nil {
				return specWrap(err, "stat %s", p)
			}
			bytes += info.Size()
			if bytes > lim.MaxBytes {
				return specErr("%s: more than %d bytes", app, lim.MaxBytes)
			}
		case t&fs.ModeSymlink != 0:
			tgt, err := osReadlink(p)
			if err != nil {
				return specWrap(err, "readlink %s", p)
			}
			if filepath.IsAbs(tgt) {
				return specErr("%s: absolute symlink %q", p, tgt)
			}
			abs := filepath.Clean(filepath.Join(filepath.Dir(p), tgt))
			r, err := filepath.Rel(root, evalLoose(abs, root, app))
			if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
				return specErr("%s: symlink %q leaves the bundle", p, tgt)
			}
		default:
			return specErr("%s: not a regular file, directory or symlink", p)
		}
		return nil
	})
}

// evalLoose maps a cleaned path under app to the same path under the resolved
// root, so the containment test compares like with like.
func evalLoose(abs, root, app string) string {
	if r, err := filepath.Rel(filepath.Clean(app), abs); err == nil {
		return filepath.Join(root, r)
	}
	return abs
}

func (s *Spec) components() ([]Component, error) {
	var cs []Component
	if s.App != "" {
		cs = append(cs, Component{App: s.App, Identifier: s.Identifier, Version: s.Version, InstallLocation: s.InstallLocation})
	} else if s.Identifier != "" || s.Version != "" || s.InstallLocation != "" {
		return nil, specErr("Identifier, Version and InstallLocation apply to App; set them on each Component")
	}
	cs = append(cs, s.Components...)
	if len(cs) == 0 {
		return nil, specErr("no application: set App or Components")
	}
	if len(cs) > 64 {
		return nil, specErr("more than 64 components")
	}
	return cs, nil
}

// Build writes the product archive described by spec.
func Build(spec Spec) (err error) {
	if spec.Output == "" {
		return specErr("Output is empty")
	}
	lim := spec.Limits.withDefaults()
	if spec.MinOSVersion != "" {
		if err := validVersion(spec.MinOSVersion); err != nil {
			return err
		}
	}
	comps, err := spec.components()
	if err != nil {
		return err
	}
	epoch := spec.Epoch
	if epoch.IsZero() {
		epoch = defaultEpoch
	}
	// The work area lives beside the output, never in a volatile directory.
	outDir := filepath.Dir(spec.Output)
	work, err := os.MkdirTemp(outDir, ".apppkg-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	resDir := filepath.Join(work, "Resources")
	if err := osMkdir(resDir, 0o755); err != nil {
		return err
	}

	res, err := stageResources(&spec, resDir, lim)
	if err != nil {
		return err
	}

	seenID := map[string]bool{}
	var pkgs []string
	var dc []distComponent
	for i := range comps {
		c := comps[i]
		if err := checkTree(c.App, lim); err != nil {
			return err
		}
		info, err := readBundleInfo(c.App)
		if err != nil {
			return err
		}
		if c.Identifier == "" {
			c.Identifier = info.ID
		}
		if c.Version == "" {
			c.Version = info.Version
		}
		if c.Identifier == "" || c.Version == "" {
			return specErr("%s: no identifier or version (set them, or fix Info.plist)", c.App)
		}
		if err := validToken(c.Identifier); err != nil {
			return specErr("identifier: %v", err)
		}
		if seenID[c.Identifier] {
			return specErr("duplicate identifier %q", c.Identifier)
		}
		seenID[c.Identifier] = true
		loc := c.InstallLocation
		if loc == "" {
			loc = "/Applications"
		}
		if !strings.HasPrefix(loc, "/") {
			return specErr("install location %q is not absolute", loc)
		}
		if c.Title == "" {
			c.Title = info.Name
		}
		pkgName := fmt.Sprintf("%d-%s.pkg", i, safeName(c.Identifier))
		pkgPath := filepath.Join(work, pkgName)
		f, err := osCreate(pkgPath)
		if err != nil {
			return err
		}
		br, err := flatpkg.BuildComponent(flatpkg.ComponentOptions{
			Components:      []string{c.App},
			Identifier:      c.Identifier,
			Version:         c.Version,
			InstallLocation: loc,
			Epoch:           epoch,
			Xattrs:          flatpkg.XattrsNone,
			MinOSVersion:    spec.MinOSVersion,
		}, f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("apppkg: component %s: %w", c.App, err)
		}
		pkgs = append(pkgs, pkgPath)
		dc = append(dc, distComponent{Component: c, File: pkgName, KBytes: br.InstallKBytes})
	}
	if spec.Title == "" {
		spec.Title = dc[0].Title
	}
	dist, err := distribution(spec, dc, res)
	if err != nil {
		return err
	}

	tmpOut := filepath.Join(work, "out.pkg")
	out, err := osCreate(tmpOut)
	if err != nil {
		return err
	}
	_, err = flatpkg.BuildProduct(flatpkg.ProductOptions{
		Packages:     pkgs,
		Distribution: dist,
		Resources:    resDir,
		Title:        spec.Title,
		Epoch:        epoch,
		TempDir:      work,
	}, out)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("apppkg: product: %w", err)
	}
	return os.Rename(tmpOut, spec.Output)
}
