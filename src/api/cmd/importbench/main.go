// Command importbench measures the Go API's memory across a full-database save import and the
// Dataset loads that follow, with production settings (S3 via a local MinIO, protobuf storage,
// in-memory Dataset cache off, explicit GOMEMLIMIT).
//
// It builds the API, starts MinIO and the API, then runs these phases:
//
//	idle     API started, nothing uploaded
//	upload   POST /api/upload with the gzipped CSV, as SaveImportPage sends it
//	persist  until percentiles are published and the one persist (after them) has finished
//	load1    GET /api/players/{id}, cold (Accept: application/x-protobuf, as the frontend sends)
//	load2    the same request again, warm
//	sizes    extra requests that only measure response sizes (JSON form); not part of the flow
//
// For each phase it records peak working set, peak commit (Windows) / RSS (Linux), wall time,
// a heap profile at the phase boundary (after a forced GC), an allocs profile at each boundary
// (diff two to get one phase's allocation), and heap profiles every -mid-interval during the
// phase so the one nearest the peak can be inspected.
//
// See scripts/import-memory-bench/README.md for usage.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type phaseStats struct {
	Name          string  `json:"name"`
	Seconds       float64 `json:"seconds"`
	PeakWSBytes   uint64  `json:"peak_working_set_bytes"`
	PeakPrivBytes uint64  `json:"peak_private_bytes"` // commit charge on Windows, 0 elsewhere
	EndWSBytes    uint64  `json:"end_working_set_bytes"`
	Status        int     `json:"http_status,omitempty"`
	Note          string  `json:"note,omitempty"`
	start         time.Time
	// excluded is harness work inside the phase (decoding and re-gzipping response bodies for
	// the size table), left out of Seconds: it runs in importbench, not in the API.
	excluded time.Duration
}

type responseInfo struct {
	Request         string `json:"request"`
	Status          int    `json:"status"`
	ContentType     string `json:"content_type"`
	ContentEncoding string `json:"content_encoding"`
	WireBytes       int64  `json:"wire_bytes"`
	RawBytes        int64  `json:"raw_bytes"`
	GzipBytes       int64  `json:"gzip_bytes"` // raw re-gzipped at default level, for comparison
	Seconds         float64
	analysis        time.Duration // spent after the body arrived, sizing it
}

type report struct {
	StartedAt     time.Time         `json:"started_at"`
	Settings      map[string]string `json:"settings"`
	Phases        []*phaseStats     `json:"phases"`
	OSPeakWSBytes uint64            `json:"os_peak_working_set_bytes"`
	DatasetID     string            `json:"dataset_id"`
	PlayerCount   int               `json:"player_count"`
	Responses     []responseInfo    `json:"responses"`
	Objects       []objectInfo      `json:"persisted_objects"`
	Failure       string            `json:"failure,omitempty"`
	LastLogLines  []string          `json:"last_log_lines,omitempty"`
}

type objectInfo struct {
	Key   string `json:"key"`
	Bytes int64  `json:"bytes"`
}

var (
	flagCSV         = flag.String("csv", "", "gzipped CSV to upload (build it with scripts/import-memory-bench/gen-csv.mjs)")
	flagOut         = flag.String("out", "", "output directory for profiles and report (required)")
	flagAPIDir      = flag.String("api-dir", ".", "src/api directory (the binary is built and run from here)")
	flagS3Server    = flag.String("s3-server", "rclone", "local S3 server to start: rclone (rclone serve s3), minio (community build), or none to use a running S3 at -s3-endpoint")
	flagS3Endpoint  = flag.String("s3-endpoint", "127.0.0.1:19000", "S3 endpoint (host:port)")
	flagS3Key       = flag.String("s3-key", "minioadmin", "S3 access key")
	flagS3Secret    = flag.String("s3-secret", "minioadmin", "S3 secret key")
	flagBucket      = flag.String("bucket", "importbench", "S3 bucket name")
	flagAPIPort     = flag.Int("api-port", 18091, "API port")
	flagDebugPort   = flag.Int("debug-port", 18092, "API pprof port")
	flagGoMemLimit  = flag.String("gomemlimit", "6979321856", "GOMEMLIMIT for the API (bytes); production value by default")
	flagCap         = flag.Uint64("cap", 0, "hard memory cap in bytes for the API process (Windows job object commit limit); 0 = none")
	flagLoads       = flag.Int("loads", 2, "number of Dataset loads after persist")
	flagMidInterval = flag.Duration("mid-interval", 2*time.Second, "interval between mid-phase heap profiles; 0 disables")
	flagSample      = flag.Duration("sample", 50*time.Millisecond, "memory sampling interval")
	flagPersistWait = flag.Duration("persist-timeout", 5*time.Minute, "max wait for background persists")
	flagSkipBuild   = flag.Bool("skip-build", false, "reuse an existing importbench-api binary")
	flagSizes       = flag.Bool("sizes", true, "after the loads, request JSON and protobuf forms again to record their sizes")
	flagBudget      = flag.String("budget", "", "budget JSON (see budget-2gib.json); exit non-zero when a budgeted phase is over its limit, missing or failed")
	flagColdLoad    = flag.Bool("cold-load", false, "after the other phases, restart the API on the same S3 data and load the Dataset once (phase cold-load)")
	flagSettle      = flag.Duration("settle", 70*time.Second, "idle time after startup before uploading (clears the startup cleanup job)")
)

func main() {
	flag.Parse()
	if *flagCSV == "" || *flagOut == "" {
		flag.Usage()
		os.Exit(2)
	}
	var budget *memoryBudget
	if *flagBudget != "" {
		b, err := loadBudget(*flagBudget)
		if err != nil {
			fmt.Fprintln(os.Stderr, "importbench:", err)
			os.Exit(2)
		}
		budget = b
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "importbench:", err)
		os.Exit(1)
	}
	if budget == nil {
		return
	}
	if lastReport == nil {
		fmt.Fprintln(os.Stderr, "importbench: no report written; budget not checked")
		os.Exit(1)
	}
	if v := budget.check(lastReport); len(v) > 0 {
		fmt.Fprintf(os.Stderr, "importbench: OVER BUDGET (%s):\n  %s\n", *flagBudget, strings.Join(v, "\n  "))
		os.Exit(3)
	}
	fmt.Printf("importbench: within budget (%s)\n", *flagBudget)
}

// lastReport is the report writeReport last wrote, for the budget check.
var lastReport *report

// coldPeakWS is the cold-load process's peak working set, folded into the whole-run peak.
var coldPeakWS uint64

func run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	out, err := filepath.Abs(*flagOut)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(out, "profiles"), 0o755); err != nil {
		return err
	}
	apiDir, err := filepath.Abs(*flagAPIDir)
	if err != nil {
		return err
	}

	rep := &report{StartedAt: time.Now(), Settings: map[string]string{}}

	// 1. Build the API.
	bin := filepath.Join(apiDir, "importbench-api"+exeSuffix())
	if !*flagSkipBuild {
		logf("building API -> %s (GOEXPERIMENT=jsonv2, as the Dockerfiles build it)", bin)
		cmd := exec.Command(goTool(apiDir), "build", "-o", bin, ".")
		cmd.Dir = apiDir
		cmd.Env = append(os.Environ(), "GOEXPERIMENT=jsonv2")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go build: %w", err)
		}
	}

	// 2. Local S3 server. The API talks to it through minio-go exactly as it talks to
	// production MinIO; the server only has to speak S3.
	if *flagS3Server != "none" {
		dataDir := filepath.Join(out, "s3-data")
		_ = os.RemoveAll(dataDir)
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			return err
		}
		var scmd *exec.Cmd
		switch *flagS3Server {
		case "rclone":
			scmd = exec.CommandContext(ctx, "rclone", "serve", "s3", dataDir, "--addr", *flagS3Endpoint,
				"--auth-key", *flagS3Key+","+*flagS3Secret, "--force-path-style=true")
		case "minio":
			// Needs a community MinIO build: MinIO AIStor (scoop's `minio` today) denies all
			// S3 operations without a licence.
			scmd = exec.CommandContext(ctx, "minio", "server", dataDir, "--address", *flagS3Endpoint, "--console-address", "127.0.0.1:0", "--quiet")
			scmd.Env = append(os.Environ(), "MINIO_ROOT_USER="+*flagS3Key, "MINIO_ROOT_PASSWORD="+*flagS3Secret)
		default:
			return fmt.Errorf("unknown -s3-server %q", *flagS3Server)
		}
		slog, _ := os.Create(filepath.Join(out, "s3-server.log"))
		defer func() { _ = slog.Close() }()
		scmd.Stdout, scmd.Stderr = slog, slog
		if err := scmd.Start(); err != nil {
			return fmt.Errorf("start %s: %w", *flagS3Server, err)
		}
		defer func() { _ = scmd.Process.Kill(); _ = scmd.Wait() }()
		if err := waitTCP(*flagS3Endpoint, 30*time.Second); err != nil {
			return fmt.Errorf("%s: %w", *flagS3Server, err)
		}
		logf("%s S3 server up at %s", *flagS3Server, *flagS3Endpoint)
	}
	s3, err := minio.New(*flagS3Endpoint, &minio.Options{Creds: credentials.NewStaticV4(*flagS3Key, *flagS3Secret, "")})
	if err != nil {
		return err
	}
	// MinIO opens its port before it can serve requests. If the API starts too early its
	// bucket check fails and it silently falls back to in-memory storage, which is not
	// production-like, so make sure the bucket exists and answers first.
	if err := ensureBucket(ctx, s3, *flagBucket, 60*time.Second); err != nil {
		return fmt.Errorf("s3 bucket: %w", err)
	}

	// 3. API with production settings.
	env := map[string]string{
		"PORT":            fmt.Sprint(*flagAPIPort),
		"DEBUG_PORT":      fmt.Sprint(*flagDebugPort),
		"USE_PROTOBUF":    "true",
		"S3_ENDPOINT":     *flagS3Endpoint,
		"S3_ACCESS_KEY":   *flagS3Key,
		"S3_SECRET_KEY":   *flagS3Secret,
		"S3_USE_SSL":      "false",
		"S3_BUCKET_NAME":  *flagBucket,
		"MAX_UPLOAD_SIZE": "100",
		"LOG_LEVEL":       "INFO",
		"ENVIRONMENT":     "production",
		"OTEL_ENABLED":    "false",
		"GOMEMLIMIT":      *flagGoMemLimit,
	}
	for k, v := range env {
		if k != "S3_SECRET_KEY" {
			rep.Settings[k] = v
		}
	}
	rep.Settings["cap_bytes"] = fmt.Sprint(*flagCap)
	rep.Settings["cold_load"] = fmt.Sprint(*flagColdLoad)
	rep.Settings["csv"] = *flagCSV
	rep.Settings["goos"] = runtime.GOOS

	apiCmd := exec.Command(bin)
	apiCmd.Dir = apiDir
	apiCmd.Env = os.Environ()
	for k, v := range env {
		apiCmd.Env = append(apiCmd.Env, k+"="+v)
	}
	apiLog, _ := os.Create(filepath.Join(out, "api.log"))
	defer func() { _ = apiLog.Close() }()
	logs := newLogWatcher(apiLog)
	apiCmd.Stdout, apiCmd.Stderr = logs, logs
	if err := apiCmd.Start(); err != nil {
		return fmt.Errorf("start api: %w", err)
	}
	exited := make(chan struct{}) // closed when the API process exits
	go func() { _ = apiCmd.Wait(); close(exited) }()
	defer func() {
		if apiCmd.ProcessState == nil {
			_ = apiCmd.Process.Kill()
		}
	}()

	proc, err := openProc(apiCmd.Process.Pid, *flagCap)
	if err != nil {
		return fmt.Errorf("open api process: %w", err)
	}
	defer proc.Close()

	apiURL := fmt.Sprintf("http://127.0.0.1:%d", *flagAPIPort)
	dbgURL := fmt.Sprintf("http://127.0.0.1:%d", *flagDebugPort)
	if err := waitHTTP(apiURL+"/api/roles", 60*time.Second, exited); err != nil {
		return fmt.Errorf("api: %w", err)
	}
	logf("api up at %s", apiURL)
	// Watchdog: a Go fatal error (e.g. "fatal error: out of memory" at the cap) should end
	// the process, but under a Windows job commit limit the crash handler itself can wedge.
	// Kill it so the in-flight request fails and the report records where it died.
	go func() {
		for {
			select {
			case <-exited:
				return
			case <-time.After(500 * time.Millisecond):
			}
			if line, ok := logs.Find("fatal error:"); ok {
				logf("api crashed: %s", line)
				time.Sleep(2 * time.Second)
				proc.Kill()
				return
			}
		}
	}()
	for _, line := range logs.Tail(1 << 20) {
		if strings.Contains(line, "Using fallback storage") || strings.Contains(line, "falling back to in-memory") {
			return fmt.Errorf("api is not using S3 storage: %s", line)
		}
	}

	// Sampler.
	var mu sync.Mutex
	var cur *phaseStats
	timeline, _ := os.Create(filepath.Join(out, "timeline.csv"))
	defer func() { _ = timeline.Close() }()
	_, _ = fmt.Fprintln(timeline, "t_ms,phase,working_set_bytes,private_bytes")
	t0 := time.Now()
	sampleDone := make(chan struct{})
	go func() {
		tick := time.NewTicker(*flagSample)
		defer tick.Stop()
		for {
			select {
			case <-sampleDone:
				return
			case <-tick.C:
			}
			ws, priv, err := proc.Mem()
			if err != nil {
				continue
			}
			mu.Lock()
			if cur != nil {
				cur.PeakWSBytes = max(cur.PeakWSBytes, ws)
				cur.PeakPrivBytes = max(cur.PeakPrivBytes, priv)
				cur.EndWSBytes = ws
				_, _ = fmt.Fprintf(timeline, "%d,%s,%d,%d\n", time.Since(t0).Milliseconds(), cur.Name, ws, priv)
			}
			mu.Unlock()
		}
	}()
	defer close(sampleDone)

	client := &http.Client{Transport: &http.Transport{DisableCompression: true}, Timeout: 10 * time.Minute}
	profIdx := 0
	var midStop chan struct{}
	var midWG sync.WaitGroup

	begin := func(name string) *phaseStats {
		p := &phaseStats{Name: name, start: time.Now()}
		mu.Lock()
		cur = p
		rep.Phases = append(rep.Phases, p)
		mu.Unlock()
		logf("phase %s", name)
		if *flagMidInterval > 0 && name != "idle" && name != "sizes" {
			midStop = make(chan struct{})
			midWG.Add(1)
			go func(stop chan struct{}) {
				defer midWG.Done()
				n := 0
				tick := time.NewTicker(*flagMidInterval)
				defer tick.Stop()
				for {
					select {
					case <-stop:
						return
					case <-tick.C:
					}
					ws, _, _ := proc.Mem()
					n++
					f := filepath.Join(out, "profiles", fmt.Sprintf("mid-%s-%02d-ws%04dMB.heap.pb.gz", name, n, ws>>20))
					_ = fetchTo(client, dbgURL+"/debug/pprof/heap", f)
				}
			}(midStop)
		}
		return p
	}
	end := func(p *phaseStats) {
		if midStop != nil {
			close(midStop)
			midWG.Wait()
			midStop = nil
		}
		p.Seconds = (time.Since(p.start) - p.excluded).Seconds()
		profIdx++
		prefix := filepath.Join(out, "profiles", fmt.Sprintf("%02d-%s-end", profIdx, p.Name))
		// Record the peak before the forced GC the profile triggers.
		mu.Lock()
		cur = nil
		mu.Unlock()
		_ = fetchTo(client, dbgURL+"/debug/pprof/allocs", prefix+".allocs.pb.gz")
		_ = fetchTo(client, dbgURL+"/debug/pprof/heap?gc=1", prefix+".heap.pb.gz")
		logf("  %s: %.1fs peak WS %d MB, peak private %d MB", p.Name, p.Seconds, p.PeakWSBytes>>20, p.PeakPrivBytes>>20)
	}

	fail := func(phase *phaseStats, err error) error {
		rep.Failure = fmt.Sprintf("phase %s: %v", phase.Name, err)
		if phase.Seconds == 0 {
			phase.Seconds = time.Since(phase.start).Seconds()
		}
		rep.LastLogLines = logs.Tail(40)
		if midStop != nil {
			close(midStop)
			midWG.Wait()
			midStop = nil
		}
		return writeReport(out, rep, proc)
	}

	// idle
	p := begin("idle")
	// The API runs a stale-duplicate cleanup one minute after startup (StartCleanupScheduler)
	// that fully retrieves every Dataset uploaded so far. Idle past it so it cannot overlap
	// the measured phases; pass -settle 0 to see the overlap.
	time.Sleep(*flagSettle)
	end(p)

	// upload
	p = begin("upload")
	csvBytes, err := os.ReadFile(*flagCSV)
	if err != nil {
		return err
	}
	body, ctype := multipartBody("playerFile", filepath.Base(strings.TrimSuffix(*flagCSV, ".gz"))+".gz", "application/gzip", csvBytes)
	upReq, _ := http.NewRequest(http.MethodPost, apiURL+"/api/upload", body)
	upReq.Header.Set("Content-Type", ctype)
	upReq.Header.Set("Accept", "*/*")
	upReq.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	info, respBody, err := doRequest(client, upReq, "POST /api/upload")
	p.Status, p.excluded = info.Status, p.excluded+info.analysis
	if err != nil {
		return fail(p, err)
	}
	rep.Responses = append(rep.Responses, info)
	var up struct {
		DatasetID   string            `json:"datasetId"`
		PlayerCount int               `json:"playerCount"`
		Players     []json.RawMessage `json:"players"`
	}
	if err := json.Unmarshal(respBody, &up); err != nil || up.DatasetID == "" {
		return fail(p, fmt.Errorf("upload response (status %d): %v %.300s", info.Status, err, respBody))
	}
	rep.DatasetID, rep.PlayerCount = up.DatasetID, up.PlayerCount
	p.Note = fmt.Sprintf("upload response carries %d players", len(up.Players))
	up.Players = nil
	end(p)

	// persist
	p = begin("persist")
	if err := logs.WaitAll(*flagPersistWait, exited,
		regexp.MustCompile(`Stored dataset \S+: \d+ players`),
		regexp.MustCompile(`Completed async percentile calculation`)); err != nil {
		return fail(p, err)
	}
	end(p)

	// loads
	for i := 1; i <= *flagLoads; i++ {
		p = begin(fmt.Sprintf("load%d", i))
		req, _ := http.NewRequest(http.MethodGet, apiURL+"/api/players/"+rep.DatasetID, nil)
		req.Header.Set("Accept", "application/x-protobuf")
		req.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
		info, _, err := doRequest(client, req, fmt.Sprintf("GET /api/players/{id} protobuf (load%d)", i))
		p.Status, p.excluded = info.Status, p.excluded+info.analysis
		rep.Responses = append(rep.Responses, info)
		if err != nil && info.Status != http.StatusRequestTimeout {
			return fail(p, err)
		}
		end(p)
		if info.Status == http.StatusRequestTimeout {
			// The timeout middleware answers 408 but the handler goroutine keeps running.
			// Follow it to completion so the real peak of that work is recorded.
			tail := begin(p.Name + "-after-408")
			if err := waitNoGoroutine(client, dbgURL, "playerDataHandler", *flagPersistWait, exited); err != nil {
				return fail(tail, err)
			}
			tail.Note = "abandoned handler still running after the 408"
			end(tail)
		}
	}

	// sizes: the same load in both formats, for size comparison only. By now the abandoned
	// or completed loads have warmed the percentile cache, so these are warm requests.
	if *flagSizes {
		p = begin("sizes")
		for _, accept := range []string{"application/json", "application/x-protobuf"} {
			req, _ := http.NewRequest(http.MethodGet, apiURL+"/api/players/"+rep.DatasetID, nil)
			req.Header.Set("Accept", accept)
			req.Header.Set("Accept-Encoding", "gzip")
			info, _, _ := doRequest(client, req, "GET /api/players/{id} "+accept+" (sizes, warm)")
			rep.Responses = append(rep.Responses, info)
		}
		end(p)
	}

	// cold load: a fresh process on the same S3 data, as after a pod restart.
	if *flagColdLoad {
		if peak, err := proc.PeakWS(); err == nil {
			rep.OSPeakWSBytes = peak
		}
		logf("phase cold-load (restarting the API)")
		proc.Kill()
		select {
		case <-exited:
		case <-time.After(30 * time.Second):
			return fmt.Errorf("api did not exit for the cold load")
		}
		cp, info, peak, err := coldLoad(bin, apiDir, out, apiCmd.Env, apiURL, dbgURL, rep.DatasetID, client)
		mu.Lock()
		rep.Phases = append(rep.Phases, cp)
		mu.Unlock()
		rep.Responses = append(rep.Responses, info)
		coldPeakWS = peak
		logf("  cold-load: %.1fs peak WS %d MB", cp.Seconds, cp.PeakWSBytes>>20)
		if err != nil {
			rep.Failure = fmt.Sprintf("phase cold-load: %v", err)
		}
	}

	// Persisted objects.
	for obj := range s3.ListObjects(ctx, *flagBucket, minio.ListObjectsOptions{Recursive: true}) {
		if obj.Err == nil {
			rep.Objects = append(rep.Objects, objectInfo{Key: obj.Key, Bytes: obj.Size})
		}
	}
	return writeReport(out, rep, proc)
}

func writeReport(out string, rep *report, proc *procHandle) error {
	if peak, err := proc.PeakWS(); err == nil {
		rep.OSPeakWSBytes = max(rep.OSPeakWSBytes, peak)
	}
	rep.OSPeakWSBytes = max(rep.OSPeakWSBytes, coldPeakWS)
	lastReport = rep
	b, _ := json.MarshalIndent(rep, "", "  ")
	if err := os.WriteFile(filepath.Join(out, "report.json"), b, 0o644); err != nil {
		return err
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# importbench report\n\nStarted %s. Dataset %s, %d players.\n\n", rep.StartedAt.Format(time.RFC3339), rep.DatasetID, rep.PlayerCount)
	if rep.Failure != "" {
		fmt.Fprintf(&md, "**FAILED:** %s\n\n", rep.Failure)
	}
	fmt.Fprintf(&md, "OS peak working set (whole run): **%s**\n\n", mb(rep.OSPeakWSBytes))
	fmt.Fprintf(&md, "| Phase | Wall | Peak WS | Peak private | WS at end | HTTP | Note |\n|---|---|---|---|---|---|---|\n")
	for _, p := range rep.Phases {
		fmt.Fprintf(&md, "| %s | %.1f s | %s | %s | %s | %s | %s |\n", p.Name, p.Seconds, mb(p.PeakWSBytes), mb(p.PeakPrivBytes), mb(p.EndWSBytes), statusStr(p.Status), p.Note)
	}
	fmt.Fprintf(&md, "\n| Response | Status | Type | Encoding | Wire | Raw | Raw re-gzipped | Time |\n|---|---|---|---|---|---|---|---|\n")
	for _, r := range rep.Responses {
		fmt.Fprintf(&md, "| %s | %d | %s | %s | %s | %s | %s | %.1f s |\n", r.Request, r.Status, r.ContentType, r.ContentEncoding, mb(uint64(r.WireBytes)), mb(uint64(r.RawBytes)), mb(uint64(r.GzipBytes)), r.Seconds)
	}
	if len(rep.Objects) > 0 {
		fmt.Fprintf(&md, "\n| Persisted object | Size |\n|---|---|\n")
		for _, o := range rep.Objects {
			fmt.Fprintf(&md, "| %s | %s |\n", o.Key, mb(uint64(o.Bytes)))
		}
	}
	if len(rep.LastLogLines) > 0 {
		fmt.Fprintf(&md, "\nLast API log lines:\n\n```\n%s\n```\n", strings.Join(rep.LastLogLines, "\n"))
	}
	fmt.Fprintf(&md, "\nSettings: `%v`\n", rep.Settings)
	if err := os.WriteFile(filepath.Join(out, "report.md"), []byte(md.String()), 0o644); err != nil {
		return err
	}
	fmt.Println(md.String())
	return nil
}

func statusStr(s int) string {
	if s == 0 {
		return ""
	}
	return fmt.Sprint(s)
}

func mb(b uint64) string {
	if b == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f MB", float64(b)/(1<<20))
}

func doRequest(client *http.Client, req *http.Request, label string) (responseInfo, []byte, error) {
	info := responseInfo{Request: label}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		info.Seconds = time.Since(start).Seconds()
		return info, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	wire, err := io.ReadAll(resp.Body)
	info.Seconds = time.Since(start).Seconds()
	info.Status = resp.StatusCode
	info.ContentType = resp.Header.Get("Content-Type")
	info.ContentEncoding = resp.Header.Get("Content-Encoding")
	info.WireBytes = int64(len(wire))
	if err != nil {
		return info, nil, err
	}
	analysed := time.Now()
	raw, err := sizeBody(&info, wire)
	info.analysis = time.Since(analysed)
	if err != nil {
		return info, nil, err
	}
	logf("  %s -> %d, %s wire, %s raw, %.1fs", label, info.Status, mb(uint64(info.WireBytes)), mb(uint64(info.RawBytes)), info.Seconds)
	if resp.StatusCode >= 300 {
		return info, raw, fmt.Errorf("%s: HTTP %d: %.300s", label, resp.StatusCode, raw)
	}
	return info, raw, nil
}

// sizeBody decodes wire as info's encoding says and records its raw and re-gzipped sizes.
func sizeBody(info *responseInfo, wire []byte) ([]byte, error) {
	raw := wire
	switch {
	case strings.Contains(info.ContentEncoding, "gzip"):
		zr, err := gzip.NewReader(bytes.NewReader(wire))
		if err != nil {
			return nil, err
		}
		if raw, err = io.ReadAll(zr); err != nil {
			return nil, err
		}
	case strings.Contains(info.ContentEncoding, "zstd"):
		zr, err := zstd.NewReader(bytes.NewReader(wire), zstd.WithDecoderMaxWindow(8<<20))
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		if raw, err = io.ReadAll(zr); err != nil {
			return nil, err
		}
	}
	info.RawBytes = int64(len(raw))
	var gz countWriter
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(raw)
	_ = zw.Close()
	info.GzipBytes = gz.n
	return raw, nil
}

type countWriter struct{ n int64 }

func (c *countWriter) Write(p []byte) (int, error) { c.n += int64(len(p)); return len(p), nil }

func multipartBody(field, filename, ctype string, content []byte) (io.Reader, string) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, field, filename))
	h.Set("Content-Type", ctype)
	part, _ := w.CreatePart(h)
	_, _ = part.Write(content)
	_ = w.Close()
	return &buf, w.FormDataContentType()
}

func fetchTo(client *http.Client, url, path string) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, resp.Body)
	return errors.Join(err, f.Close())
}

func ensureBucket(ctx context.Context, s3 *minio.Client, bucket string, d time.Duration) error {
	deadline := time.Now().Add(d)
	var lastErr error
	for time.Now().Before(deadline) {
		exists, err := s3.BucketExists(ctx, bucket)
		if err == nil && !exists {
			err = s3.MakeBucket(ctx, bucket, minio.MakeBucketOptions{})
		}
		if err == nil {
			if exists, err = s3.BucketExists(ctx, bucket); err == nil && exists {
				return nil
			}
		}
		lastErr = err
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("not ready after %s: %v", d, lastErr)
}

// waitNoGoroutine waits until no goroutine stack mentions fn.
func waitNoGoroutine(client *http.Client, dbgURL, fn string, d time.Duration, exited <-chan struct{}) error {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return errors.New("api process exited")
		default:
		}
		resp, err := client.Get(dbgURL + "/debug/pprof/goroutine?debug=2")
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if !bytes.Contains(b, []byte(fn)) {
				return nil
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("%s still running after %s", fn, d)
}

func waitTCP(addr string, d time.Duration) error {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = c.Close()
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("%s not reachable after %s", addr, d)
}

func waitHTTP(url string, d time.Duration, exited <-chan struct{}) error {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return errors.New("api process exited during startup")
		default:
		}
		if resp, err := http.Get(url); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode < 500 {
				return nil
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("%s not healthy after %s", url, d)
}

// logWatcher tees API output to a file and lets the driver wait for log lines.
type logWatcher struct {
	mu    sync.Mutex
	file  io.Writer
	lines []string
	part  []byte
	cond  *sync.Cond
}

func newLogWatcher(file io.Writer) *logWatcher {
	l := &logWatcher{file: file}
	l.cond = sync.NewCond(&l.mu)
	return l
}

func (l *logWatcher) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.file.Write(p)
	l.part = append(l.part, p...)
	sc := bufio.NewScanner(bytes.NewReader(l.part))
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	consumed := 0
	for sc.Scan() {
		line := sc.Text()
		if consumed+len(line)+1 > len(l.part) {
			break // incomplete trailing line
		}
		consumed += len(line) + 1
		l.lines = append(l.lines, line)
	}
	l.part = append(l.part[:0], l.part[consumed:]...)
	l.cond.Broadcast()
	return len(p), nil
}

func (l *logWatcher) Tail(n int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines[max(0, len(l.lines)-n):]...)
}

// WaitAll blocks until every pattern has matched a log line written after the call began
// matching from the start of the log, or the timeout passes, or the process exits.
func (l *logWatcher) WaitAll(d time.Duration, exited <-chan struct{}, pats ...*regexp.Regexp) error {
	deadline := time.Now().Add(d)
	done := make([]bool, len(pats))
	scanned := 0
	for {
		l.mu.Lock()
		for ; scanned < len(l.lines); scanned++ {
			for i, p := range pats {
				if !done[i] && p.MatchString(l.lines[scanned]) {
					done[i] = true
				}
			}
		}
		l.mu.Unlock()
		all := true
		for _, d := range done {
			all = all && d
		}
		if all {
			return nil
		}
		select {
		case <-exited:
			return errors.New("api process exited")
		default:
		}
		if time.Now().After(deadline) {
			var missing []string
			for i, p := range pats {
				if !done[i] {
					missing = append(missing, p.String())
				}
			}
			return errors.New("timed out waiting for log lines: " + strings.Join(missing, ", "))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// goTool is the go command of the module's toolchain (go.mod: Go 1.26). An older go front end
// on PATH crashes when GOEXPERIMENT=jsonv2 is set, before it can switch toolchains, so ask it
// for the module toolchain's GOROOT without the experiment and run that go directly.
func goTool(apiDir string) string {
	cmd := exec.Command("go", "env", "GOROOT")
	cmd.Dir = apiDir
	if out, err := cmd.Output(); err == nil {
		p := filepath.Join(strings.TrimSpace(string(out)), "bin", "go"+exeSuffix())
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "go"
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func logf(format string, args ...any) {
	fmt.Printf("[importbench %s] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

// Find returns the first log line containing s.
func (l *logWatcher) Find(s string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, line := range l.lines {
		if strings.Contains(line, s) {
			return line, true
		}
	}
	if bytes.Contains(l.part, []byte(s)) {
		return string(l.part), true
	}
	return "", false
}
