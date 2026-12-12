//go:build !windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type procHandle struct{ pid int }

// openProc opens the API process for memory queries. A hard cap is not applied here: on
// Linux run the whole benchmark under a cgroup instead, for example
// `systemd-run --user --scope -p MemoryMax=2G go run ./cmd/importbench ...`.
func openProc(pid int, capBytes uint64) (*procHandle, error) {
	if capBytes > 0 {
		fmt.Fprintln(os.Stderr, "importbench: -cap is Windows-only; use a cgroup (systemd-run -p MemoryMax=...) on Linux")
	}
	return &procHandle{pid: pid}, nil
}

func (p *procHandle) status(field string) (uint64, error) {
	f, err := os.Open(fmt.Sprintf("/proc/%d/status", p.pid))
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), field+":"); ok {
			kb, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			return kb * 1024, err
		}
	}
	return 0, errors.New(field + " not found")
}

// Mem returns RSS; private bytes are not reported off Windows.
func (p *procHandle) Mem() (ws, priv uint64, err error) {
	ws, err = p.status("VmRSS")
	return ws, 0, err
}

// PeakWS returns the high-water RSS.
func (p *procHandle) PeakWS() (uint64, error) { return p.status("VmHWM") }

func (p *procHandle) Close() {}

// Kill terminates the API.
func (p *procHandle) Kill() {
	if pr, err := os.FindProcess(p.pid); err == nil {
		_ = pr.Kill()
	}
}
