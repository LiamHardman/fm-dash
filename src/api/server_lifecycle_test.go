package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// runServerEnv makes the test binary run the server instead of the tests (see TestMain).
const runServerEnv = "FMDASH_TEST_RUN_SERVER"

type serverProcess struct {
	cmd    *exec.Cmd
	base   string
	log    *bytes.Buffer
	exited chan error
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
}

func startServerProcess(t *testing.T, datasetsDir string) *serverProcess {
	t.Helper()
	port := freePort(t)
	p := &serverProcess{base: "http://127.0.0.1:" + port, log: &bytes.Buffer{}, exited: make(chan error, 1)}
	p.cmd = exec.Command(os.Args[0])
	p.cmd.Env = append(os.Environ(), runServerEnv+"=1", "PORT="+port, "DEBUG_PORT="+freePort(t),
		"DATASETS_DIR="+datasetsDir, "S3_ENDPOINT=", "USE_PROTOBUF=true", "OTEL_ENABLED=false")
	p.cmd.Stdout, p.cmd.Stderr = p.log, p.log
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { p.exited <- p.cmd.Wait() }()
	t.Cleanup(func() { _ = p.cmd.Process.Kill() })
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if resp, err := http.Get(p.base + "/api/ready"); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return p
			}
		}
	}
	t.Fatal("the server did not become ready")
	return nil
}

func (p *serverProcess) terminate(t *testing.T) {
	t.Helper()
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-p.exited:
		if err != nil {
			t.Fatalf("the server did not exit cleanly: %v\n%s", err, p.log)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("the server did not exit after SIGTERM")
	}
}

// An upload is answered before its Dataset is saved. A SIGTERM straight after the answer must
// not lose it.
func TestUploadSurvivesAnImmediateRestart(t *testing.T) {
	if testing.Short() || runtime.GOOS == "windows" {
		t.Skip("runs the server as a process and signals it")
	}
	dir := t.TempDir()
	server := startServerProcess(t, dir)
	body, contentType := multipartUpload(t, "save.csv.gz", syntheticCSVGz(t, 5000, 99))
	resp, err := http.Post(server.base+"/api/upload", contentType, body)
	if err != nil {
		t.Fatal(err)
	}
	var uploaded struct {
		DatasetID string `json:"datasetId"`
	}
	err = json.NewDecoder(resp.Body).Decode(&uploaded)
	_ = resp.Body.Close()
	if err != nil || uploaded.DatasetID == "" {
		t.Fatalf("upload answered %d: %v", resp.StatusCode, err)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Log("the Dataset was already saved when the upload was answered; the test proves little")
	}
	server.terminate(t)

	restarted := startServerProcess(t, dir)
	resp, err = http.Get(restarted.base + "/api/dataset-status/" + uploaded.DatasetID)
	if err != nil {
		t.Fatal(err)
	}
	status, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(status), saveStatusSaved) {
		t.Errorf("status after the restart: %d %s", resp.StatusCode, status)
	}
	resp, err = http.Get(restarted.base + "/api/leagues/" + uploaded.DatasetID)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("the Dataset does not load after the restart: %d", resp.StatusCode)
	}
	restarted.terminate(t)
}

func TestHealthAndReadinessDuringShutdown(t *testing.T) {
	get := func(h http.HandlerFunc) int {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		return rec.Code
	}
	if code := get(readyHandler); code != http.StatusOK {
		t.Errorf("ready: %d", code)
	}
	shuttingDown.Store(true)
	t.Cleanup(func() { shuttingDown.Store(false) })
	if code := get(readyHandler); code != http.StatusServiceUnavailable {
		t.Errorf("ready while shutting down: %d, want 503", code)
	}
	if code := get(healthHandler); code != http.StatusOK {
		t.Errorf("health while shutting down: %d", code)
	}
}

// Storage being down must take the server out of rotation without restarting it: a restart
// would lose the Datasets that could not be saved.
func TestStorageOutageFailsReadinessButNotLiveness(t *testing.T) {
	original := storage
	t.Cleanup(func() { storage = original })
	storage = &S3Storage{}
	rec := httptest.NewRecorder()
	readyHandler(rec, httptest.NewRequest(http.MethodGet, "/api/ready", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("ready: %d, want 503", rec.Code)
	}
	rec = httptest.NewRecorder()
	healthHandler(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("health: %d, want 200", rec.Code)
	}
}

func TestShutdownTimeoutSetting(t *testing.T) {
	for value, want := range map[string]time.Duration{"": defaultShutdownTimeout, "50": 50 * time.Second, "0": defaultShutdownTimeout, "x": defaultShutdownTimeout} {
		t.Setenv("SHUTDOWN_TIMEOUT_SECONDS", value)
		if got := shutdownTimeout(); got != want {
			t.Errorf("%q: %v, want %v", value, got, want)
		}
	}
}

func TestDatasetSaveTracker(t *testing.T) {
	tracker := &datasetSaveTracker{status: map[string]string{}}
	finishA, finishB := tracker.begin("a"), tracker.begin("b")
	short, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if left := tracker.wait(short); left != 2 {
		t.Errorf("%d saves left at the timeout, want 2", left)
	}
	finishA(nil)
	finishB(errors.New("storage is down"))
	long, cancelLong := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelLong()
	if left := tracker.wait(long); left != 0 {
		t.Errorf("%d saves left, want 0", left)
	}
	if _, tracked := tracker.get("a"); tracked {
		t.Error("a finished save is still tracked")
	}
	if status, _ := tracker.get("b"); status != saveStatusFailed {
		t.Errorf("status %q, want failed", status)
	}
}
