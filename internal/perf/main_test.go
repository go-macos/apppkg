// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

package main

import (
	"strings"
	"testing"
)

func TestParseLoad(t *testing.T) {
	if v, err := parseLoad("{ 61.03 49.96 31.65 }\n"); err != nil || v != 61.03 {
		t.Errorf("got %v, %v", v, err)
	}
	for _, s := range []string{"", "{ }\n"} {
		if _, err := parseLoad(s); err == nil || !strings.Contains(err.Error(), "no loadavg") {
			t.Errorf("parseLoad(%q) = %v", s, err)
		}
	}
	if _, err := parseLoad("{ x 1 2 }"); err == nil {
		t.Error("parseLoad accepted a non-number")
	}
}
