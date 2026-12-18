// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

package main

import "testing"

func TestParseLoad(t *testing.T) {
	if v, err := parseLoad("{ 61.03 49.96 31.65 }\n"); err != nil || v != 61.03 {
		t.Errorf("got %v, %v", v, err)
	}
	for _, s := range []string{"", "{ }\n", "{ x 1 2 }"} {
		if _, err := parseLoad(s); err == nil {
			t.Errorf("parseLoad(%q) accepted", s)
		}
	}
}
