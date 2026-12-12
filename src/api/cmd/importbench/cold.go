package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// coldLoad starts a fresh API process on the same settings and S3 data, as after a pod
// restart, and makes the first Dataset load right away (before the startup cleanup job). It
// samples that process on its own and returns the phase and the process's peak working set.
func coldLoad(bin, apiDir, out string, env []string, apiURL, dbgURL, datasetID string, client *http.Client) (*phaseStats, responseInfo, uint64, error) {
	p := &phaseStats{Name: "cold-load", Note: "fresh API process, first load before the startup cleanup job"}
	cmd := exec.Command(bin)
	cmd.Dir = apiDir
	cmd.Env = env
	logFile, err := os.Create(filepath.Join(out, "api-cold.log"))
	if err != nil {
		return p, responseInfo{}, 0, err
	}
	defer func() { _ = logFile.Close() }()
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		return p, responseInfo{}, 0, fmt.Errorf("start api: %w", err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	proc, err := openProc(cmd.Process.Pid, *flagCap)
	if err != nil {
		_ = cmd.Process.Kill()
		return p, responseInfo{}, 0, fmt.Errorf("open api process: %w", err)
	}
	defer func() {
		proc.Kill()
		select {
		case <-exited:
		case <-time.After(10 * time.Second):
		}
		proc.Close()
	}()
	if err := waitHTTP(apiURL+"/api/roles", 60*time.Second, exited); err != nil {
		return p, responseInfo{}, 0, fmt.Errorf("api: %w", err)
	}

	stop := make(chan struct{})
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		tick := time.NewTicker(*flagSample)
		defer tick.Stop()
		for {
			if ws, priv, err := proc.Mem(); err == nil {
				p.PeakWSBytes = max(p.PeakWSBytes, ws)
				p.PeakPrivBytes = max(p.PeakPrivBytes, priv)
				p.EndWSBytes = ws
			}
			select {
			case <-stop:
				return
			case <-tick.C:
			}
		}
	}()
	start := time.Now()
	req, _ := http.NewRequest(http.MethodGet, apiURL+"/api/players/"+datasetID, nil)
	req.Header.Set("Accept", "application/x-protobuf")
	req.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	info, _, reqErr := doRequest(client, req, "GET /api/players/{id} protobuf (cold-load)")
	p.Status = info.Status
	if info.Status == http.StatusRequestTimeout {
		// Follow the abandoned handler so its peak counts, as the main loads do.
		_ = waitNoGoroutine(client, dbgURL, "playerDataHandler", *flagPersistWait, exited)
	}
	p.Seconds = (time.Since(start) - info.analysis).Seconds() // as in the main phases
	close(stop)
	<-sampled
	_ = fetchTo(client, dbgURL+"/debug/pprof/heap?gc=1", filepath.Join(out, "profiles", "cold-load-end.heap.pb.gz"))
	peak, _ := proc.PeakWS()
	if reqErr != nil && info.Status != http.StatusRequestTimeout {
		return p, info, peak, reqErr
	}
	return p, info, peak, nil
}
