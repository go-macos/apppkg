// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

package apppkg

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strings"
)

type distComponent struct {
	Component
	File   string
	KBytes int
}

// resources maps a Distribution role to the staged file name under Resources.
type resources struct {
	Welcome, ReadMe, License, Conclusion, Background string
}

var textTypes = map[string]string{
	".html": "text/html",
	".htm":  "text/html",
	".rtf":  "text/rtf",
	".txt":  "text/plain",
}

var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".tif": true, ".tiff": true, ".pdf": true}

func stage(role, src, dir string, lim Limits, allowed func(ext string) bool) (string, error) {
	if src == "" {
		return "", nil
	}
	ext := strings.ToLower(filepath.Ext(src))
	if !allowed(ext) {
		return "", specErr("%s %q: unsupported extension %q", role, src, ext)
	}
	b, err := readLimited(src, lim.MaxResource)
	if err != nil {
		return "", specErr("%s: %v", role, err)
	}
	name := role + ext
	if err := osWriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

func stageResources(s *Spec, dir string, lim Limits) (r resources, err error) {
	isText := func(ext string) bool { _, ok := textTypes[ext]; return ok }
	isImg := func(ext string) bool { return imageExts[ext] }
	if r.Welcome, err = stage("welcome", s.Welcome, dir, lim, isText); err != nil {
		return
	}
	if r.ReadMe, err = stage("readme", s.ReadMe, dir, lim, isText); err != nil {
		return
	}
	if r.License, err = stage("license", s.License, dir, lim, isText); err != nil {
		return
	}
	if r.Conclusion, err = stage("conclusion", s.Conclusion, dir, lim, isText); err != nil {
		return
	}
	r.Background, err = stage("background", s.Background, dir, lim, isImg)
	return
}

// validToken accepts the characters a reverse-DNS identifier or a choice id
// may carry, so nothing needs XML or path escaping downstream.
func validToken(s string) error {
	if s == "" || len(s) > 255 {
		return fmt.Errorf("%q: empty or longer than 255 bytes", s)
	}
	for _, c := range s {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_'
		if !ok {
			return fmt.Errorf("%q: character %q not allowed", s, c)
		}
	}
	return nil
}

func safeName(s string) string { return s }

func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func fileElem(tag, name string) string {
	if name == "" {
		return ""
	}
	mt := textTypes[strings.ToLower(filepath.Ext(name))]
	return fmt.Sprintf("    <%s file=\"%s\" mime-type=\"%s\"/>\n", tag, esc(name), mt)
}

var alignments = map[string]bool{
	"center": true, "left": true, "right": true, "top": true, "bottom": true,
	"topleft": true, "topright": true, "bottomleft": true, "bottomright": true,
}

// distribution renders the Distribution document. A single component gives no
// Customize button (customize="never"); several give the choices outline.
func distribution(s Spec, cs []distComponent, r resources) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\" standalone=\"yes\"?>\n")
	b.WriteString("<installer-gui-script minSpecVersion=\"2\">\n")
	fmt.Fprintf(&b, "    <title>%s</title>\n", esc(s.Title))
	b.WriteString(fileElem("welcome", r.Welcome))
	b.WriteString(fileElem("readme", r.ReadMe))
	b.WriteString(fileElem("license", r.License))
	b.WriteString(fileElem("conclusion", r.Conclusion))
	if r.Background != "" {
		al := s.BackgroundAlignment
		if al == "" {
			al = "bottomleft"
		}
		if !alignments[al] {
			return nil, specErr("background alignment %q", al)
		}
		mt := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".tif": "image/tiff", ".tiff": "image/tiff", ".pdf": "application/pdf"}[strings.ToLower(filepath.Ext(r.Background))]
		fmt.Fprintf(&b, "    <background file=\"%s\" mime-type=\"%s\" alignment=\"%s\" scaling=\"none\"/>\n", esc(r.Background), mt, al)
	}
	custom := "never"
	if len(cs) > 1 {
		custom = "allow"
	}
	fmt.Fprintf(&b, "    <options customize=\"%s\" require-scripts=\"false\"", custom)
	if s.HostArchitectures != "" {
		if err := validArch(s.HostArchitectures); err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, " hostArchitectures=\"%s\"", esc(s.HostArchitectures))
	}
	b.WriteString("/>\n")
	if s.MinOSVersion != "" {
		if err := validVersion(s.MinOSVersion); err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "    <allowed-os-versions>\n        <os-version min=\"%s\"/>\n    </allowed-os-versions>\n", esc(s.MinOSVersion))
	}
	// "Install for me only" needs no administrator: the user-home domain.
	b.WriteString("    <domains enable_anywhere=\"false\" enable_currentUserHome=\"true\" enable_localSystem=\"true\"/>\n")
	b.WriteString("    <choices-outline>\n")
	if len(cs) == 1 {
		b.WriteString("        <line choice=\"default\">\n            <line choice=\"" + esc(cs[0].Identifier) + "\"/>\n        </line>\n")
	} else {
		for _, c := range cs {
			b.WriteString("        <line choice=\"" + esc(c.Identifier) + "\"/>\n")
		}
	}
	b.WriteString("    </choices-outline>\n")
	if len(cs) == 1 {
		b.WriteString("    <choice id=\"default\"/>\n")
	}
	for _, c := range cs {
		fmt.Fprintf(&b, "    <choice id=\"%s\" title=\"%s\"", esc(c.Identifier), esc(c.Title))
		if c.Description != "" {
			fmt.Fprintf(&b, " description=\"%s\"", esc(c.Description))
		}
		if len(cs) == 1 {
			b.WriteString(" visible=\"false\"")
		} else {
			if c.Required {
				b.WriteString(" enabled=\"false\" selected=\"true\"")
			} else if c.Deselected {
				b.WriteString(" start_selected=\"false\"")
			}
		}
		fmt.Fprintf(&b, ">\n        <pkg-ref id=\"%s\"/>\n    </choice>\n", esc(c.Identifier))
	}
	for _, c := range cs {
		fmt.Fprintf(&b, "    <pkg-ref id=\"%s\" version=\"%s\" onConclusion=\"none\" installKBytes=\"%d\">%s</pkg-ref>\n",
			esc(c.Identifier), esc(c.Version), c.KBytes, esc(c.File))
	}
	b.WriteString("</installer-gui-script>\n")
	return b.Bytes(), nil
}

func validArch(s string) error {
	for _, a := range strings.Split(s, ",") {
		if a != "arm64" && a != "x86_64" && a != "i386" && a != "ppc" {
			return specErr("host architecture %q", a)
		}
	}
	return nil
}

func validVersion(s string) error {
	if s == "" || len(s) > 32 {
		return specErr("os version %q", s)
	}
	for _, c := range s {
		if c != '.' && (c < '0' || c > '9') {
			return specErr("os version %q", s)
		}
	}
	if s[0] == '.' || s[len(s)-1] == '.' || strings.Contains(s, "..") {
		return specErr("os version %q", s)
	}
	return nil
}
