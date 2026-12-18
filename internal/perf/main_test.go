// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

package main

import (
	"strings"
	"testing"
)

func TestLoad1(t *testing.T) {
	old := sysctlLoad
	defer func() { sysctlLoad = old }()
	feed := func(s string) (float64, error) {
		sysctlLoad = func() string { return s }
		return load1()
	}
	if v, err := feed("{ 61.03 49.96 31.65 }\n"); err != nil || v != 61.03 {
		t.Errorf("got %v, %v", v, err)
	}
	for _, s := range []string{"", "{ }\n"} {
		if _, err := feed(s); err == nil || !strings.Contains(err.Error(), "no loadavg") {
			t.Errorf("load1(%q) = %v", s, err)
		}
	}
	if _, err := feed("{ x 1 2 }"); err == nil {
		t.Error("load1 accepted a non-number")
	}
}
