// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

package apppkg

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzInfoPlist feeds arbitrary bytes as the bundle's Info.plist: the parser
// must refuse or accept, never panic or hang.
func FuzzInfoPlist(f *testing.F) {
	f.Add([]byte(strings.NewReplacer("%ID%", "org.example.a", "%NAME%", "A").Replace(infoPlist)))
	f.Add([]byte(`<?xml version="1.0"?><plist version="1.0"><dict/></plist>`))
	f.Add([]byte("bplist00"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "A.app", "Contents"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "A.app", "Contents", "Info.plist"), b, 0o644); err != nil {
			t.Fatal(err)
		}
		_, _ = readBundleInfo(filepath.Join(dir, "A.app"))
	})
}

// FuzzDistribution renders the Distribution from arbitrary titles and
// descriptions: the result must always be well-formed XML.
func FuzzDistribution(f *testing.F) {
	f.Add("Title", "desc", "org.example.a", "1.0")
	f.Add(`"><x/>`, "&<>'\"", "a.b", "1")
	f.Add("\x00\xff", "\u2028", "a_b-c", "9.9.9")
	f.Fuzz(func(t *testing.T, title, desc, id, ver string) {
		if validToken(id) != nil {
			return
		}
		c := distComponent{Component: Component{Identifier: id, Version: ver, Title: title, Description: desc}, File: "0-x.pkg", KBytes: 1}
		for _, cs := range [][]distComponent{{c}, {c, c}} {
			d, err := distribution(Spec{Title: title}, cs, resources{Welcome: "welcome.html"})
			if err != nil {
				t.Fatal(err)
			}
			if err := xml.Unmarshal(d, new(struct{ XMLName xml.Name })); err != nil {
				t.Fatalf("not well-formed: %v\n%s", err, d)
			}
		}
	})
}
