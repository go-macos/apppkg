// SPDX-License-Identifier: MIT
// Copyright (c) 2026, the go-macos/apppkg authors

// Command perf compares apppkg with Apple's pkgbuild + productbuild on the
// same bundle, single core, in interleaved rounds, and refuses to measure when
// the machine is loaded. macOS only.
//
//	go run ./internal/perf -app X.app -rounds 7
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-macos/apppkg"
)

// load1 reads the 1-minute load; a failing sysctl gives empty output, which
// parseLoad refuses.
func load1() (float64, error) {
	out := sysctlLoad()
	f := strings.Fields(strings.Trim(out, "{} \n"))
	if len(f) == 0 {
		return 0, fmt.Errorf("no loadavg in %q", out)
	}
	return strconv.ParseFloat(f[0], 64)
}

// sysctlLoad is a seam so tests can feed load1 any output.
var sysctlLoad = func() string {
	out, _ := exec.Command("sysctl", "-n", "vm.loadavg").Output()
	return string(out)
}

func median(d []time.Duration) time.Duration {
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return d[len(d)/2]
}

func main() {
	app := flag.String("app", "", "bundle to package")
	rounds := flag.Int("rounds", 7, "interleaved rounds")
	maxLoad := flag.Float64("max-load", 8, "refuse above this 1-minute load")
	flag.Parse()
	if *app == "" {
		fmt.Fprintln(os.Stderr, "perf: -app is required")
		os.Exit(2)
	}
	if l, err := load1(); err != nil || l > *maxLoad {
		fmt.Fprintf(os.Stderr, "perf: 1-minute load %v (err %v) is above %v: not measuring\n", l, err, *maxLoad)
		os.Exit(3)
	}
	runtime.GOMAXPROCS(1)
	dir, err := os.MkdirTemp(".", "perf-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer os.RemoveAll(dir)
	var ours, apple []time.Duration
	for i := 0; i < *rounds; i++ {
		t0 := time.Now()
		if err := apppkg.Build(apppkg.Spec{Output: filepath.Join(dir, "a.pkg"), App: *app}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		ours = append(ours, time.Since(t0))

		t0 = time.Now()
		c := filepath.Join(dir, "c.pkg")
		if out, err := exec.Command("pkgbuild", "--component", *app, "--install-location", "/Applications", c).CombinedOutput(); err != nil {
			fmt.Fprintln(os.Stderr, "pkgbuild:", err, string(out))
			os.Exit(1)
		}
		if out, err := exec.Command("productbuild", "--package", c, filepath.Join(dir, "p.pkg")).CombinedOutput(); err != nil {
			fmt.Fprintln(os.Stderr, "productbuild:", err, string(out))
			os.Exit(1)
		}
		apple = append(apple, time.Since(t0))
		_ = os.Remove(c)
		_ = os.Remove(filepath.Join(dir, "p.pkg"))
	}
	a, b := median(ours), median(apple)
	fmt.Printf("apppkg median %v, pkgbuild+productbuild median %v, ratio %.2f (rounds %d)\n", a, b, float64(a)/float64(b), *rounds)
}
