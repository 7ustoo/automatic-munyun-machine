package main

// v1.3: local-only HTTP dashboard.
//
// A local app page bound to 127.0.0.1 on an OS-assigned port. The tray's
// "Open dashboard" action opens it in the platform window host (WebView2 on
// Windows, Chromium app mode elsewhere). The dashboard reads the same JSON
// files the tray + watchdog already read and presents them as a single page.
//
// Security model: localhost-only bind. There are no state-changing
// endpoints in MVP — pure read-only status surface. Anything action-y
// stays in the tray menu or Telegram.
//
// Lifecycle: started from main.go after isConfigured passes (or after
// the tray transitions out of needsSetup mode). Shut down via Shutdown()
// from onTrayExit so the wrapper exits cleanly with no leaked port.

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed dashboard.html
var dashboardHTML []byte

//go:embed logo.png
var logoPNG []byte // v2.2: served as the app-window favicon

// dashboardServer owns the HTTP listener + handler mux. Construct with
// startDashboard(); release with Shutdown().
type dashboardServer struct {
	installDir string
	listener   net.Listener
	srv        *http.Server
	sup        *supervisor // v2.1: lets POST endpoints start/stop the bot poller
	csrfToken  string      // v2.1: required on POST; injected into the served HTML
}

// startDashboard binds a free port on 127.0.0.1 and starts serving in a
// goroutine. Returns immediately once the listener is bound so the caller
// can read Port()/URL() right away. The chosen port is also written to
// data/dashboard-port.txt for any external reader (CLI, scripts, debug).
//
// v2.1: takes the supervisor so the action endpoints (Scrape now, enable/
// disable Telegram) can drive the bot. A per-process CSRF token guards every
// state-changing POST — a random web page can reach 127.0.0.1 but can't read
// the served HTML (same-origin), so it can't learn the token.
func startDashboard(installDir string, sup *supervisor) (*dashboardServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("dashboard listen: %w", err)
	}

	tokBytes := make([]byte, 16)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, fmt.Errorf("dashboard csrf token: %w", err)
	}

	d := &dashboardServer{
		installDir: installDir,
		listener:   ln,
		sup:        sup,
		csrfToken:  hex.EncodeToString(tokBytes),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", d.guardGet(d.handleIndex))
	mux.HandleFunc("/favicon.png", d.handleFavicon) // v2.2: AMM icon in the app window
	mux.HandleFunc("/favicon.ico", d.handleFavicon)
	// v5.0: read-only GETs are wrapped in guardGet (loopback-Host check) so a
	// DNS-rebinding page can't read the user's job data / resume keywords / VA
	// email. No CSRF token needed to read; the Host check is the gate.
	mux.HandleFunc("/api/status", d.guardGet(d.handleStatus))
	mux.HandleFunc("/api/batch", d.guardGet(d.handleBatch))     // GET: full ranked batch (all jobs + matched)
	mux.HandleFunc("/api/history", d.guardGet(d.handleHistory)) // GET: daily snapshots → Trends + leaderboard (v4.6)
	mux.HandleFunc("/api/smart-match", d.guardGet(d.handleSmartMatch))
	mux.HandleFunc("/api/smart-trends", d.guardGet(d.handleSmartTrends))
	mux.HandleFunc("/api/batch/descriptions", d.guardGet(d.handleBatchDescriptions))
	mux.HandleFunc("/api/batch/descriptions/retry", d.guardPost(d.handleBatchDescriptionsRetry))
	mux.HandleFunc("/api/smart-match/action", d.guardPost(d.handleSmartAction))
	mux.HandleFunc("/api/smart-match/prepare", d.guardPost(d.handleSmartPrepare))
	mux.HandleFunc("/api/smart-match/import", d.guardPost(d.handleSmartImport))
	mux.HandleFunc("/api/smart-match/review", d.guardPost(d.handleSmartReview))
	mux.HandleFunc("/api/smart-match/connection", d.guardGet(d.handleSmartConnection))
	mux.HandleFunc("/api/smart-match/connect", d.guardPost(d.handleSmartConnect))
	mux.HandleFunc("/api/settings", d.guardGet(d.handleSettings))        // GET: editable knobs + search terms
	mux.HandleFunc("/api/export", d.guardGet(d.handleExport))            // GET ?format=txt|csv[&archive=id]: number·title·apply-link export (v2.4, archives v7.2)
	mux.HandleFunc("/api/archive", d.guardGet(d.handleArchiveList))      // GET: previous scrapes index (v7.2)
	mux.HandleFunc("/api/archive/batch", d.guardGet(d.handleArchiveGet)) // GET ?id=: one archived batch's jobs (v7.2)
	mux.HandleFunc("/api/jobs-txt", d.guardGet(d.handleExport))          // legacy alias (pre-v2.4 bookmark) → txt export
	// v2.1 state-changing endpoints — all gated by guardPost (token + Host).
	mux.HandleFunc("/api/scrape", d.guardPost(d.handleScrape))
	mux.HandleFunc("/api/job/action", d.guardPost(d.handleJobAction))
	mux.HandleFunc("/api/jobs/open-all", d.guardPost(d.handleJobsOpenAll))
	mux.HandleFunc("/api/exclusions", d.guardGet(d.handleExclusionsGet)) // v7.7: current batch's ✕ list
	mux.HandleFunc("/api/job/exclude", d.guardPost(d.handleJobExclude))  // v7.7: toggle one job's ✕
	mux.HandleFunc("/api/settings/set", d.guardPost(d.handleSettingsSet))
	mux.HandleFunc("/api/score/mute", d.guardPost(d.handleScoreMute))         // v4.0
	mux.HandleFunc("/api/config/backups", d.guardGet(d.handleConfigBackups))  // v4.0 (read-only)
	mux.HandleFunc("/api/config/restore", d.guardPost(d.handleConfigRestore)) // v4.0
	mux.HandleFunc("/api/jobs/add", d.guardPost(d.handleJobsAdd))
	mux.HandleFunc("/api/jobs/remove", d.guardPost(d.handleJobsRemove))
	mux.HandleFunc("/api/jobs/engine", d.guardPost(d.handleJobsEngine)) // v7.3: per-term source routing
	mux.HandleFunc("/api/jobs/clear", d.guardPost(d.handleJobsClear))   // v2.8: clear all terms
	mux.HandleFunc("/api/skip/add", d.guardPost(d.handleSkipAdd))       // v4.6: block a company
	mux.HandleFunc("/api/skip/remove", d.guardPost(d.handleSkipRemove)) // v4.6: unblock a company
	mux.HandleFunc("/api/jobs/mode", d.guardPost(d.handleJobsMode))
	mux.HandleFunc("/api/suggest", d.guardPost(d.handleSuggest)) // v2.8: re-suggest from current CV
	mux.HandleFunc("/api/telegram/validate", d.guardPost(d.handleTelegramValidate))
	mux.HandleFunc("/api/telegram/detect", d.guardPost(d.handleTelegramDetect))
	mux.HandleFunc("/api/telegram/save", d.guardPost(d.handleTelegramSave))
	mux.HandleFunc("/api/telegram/disable", d.guardPost(d.handleTelegramDisable))
	// v4.3: email-to-VA. validate = Gmail SMTP login check; save = verify +
	// test-send + persist creds to .env; send = email the current batch now;
	// disable = strip creds + turn the knobs off. All state-changing (POST + CSRF).
	mux.HandleFunc("/api/email/validate", d.guardPost(d.handleEmailValidate))
	mux.HandleFunc("/api/email/save", d.guardPost(d.handleEmailSave))
	mux.HandleFunc("/api/email/oauth/start", d.guardPost(d.handleEmailOAuthStart))
	mux.HandleFunc("/oauth/google/callback", d.handleEmailOAuthCallback)
	mux.HandleFunc("/api/email/send", d.guardPost(d.handleEmailSend))
	mux.HandleFunc("/api/email/disable", d.guardPost(d.handleEmailDisable))
	// v2.5: resume rescan + self-update.
	mux.HandleFunc("/api/update/check", d.guardGet(d.handleUpdateCheck)) // GET: current vs latest
	mux.HandleFunc("/api/window/open", d.guardPost(d.handleWindowOpen))
	mux.HandleFunc("/api/resume/upload", d.guardPost(d.handleResumeUpload))
	mux.HandleFunc("/api/resume", d.guardGet(d.handleResumeGet))
	mux.HandleFunc("/api/resume/analyze", d.guardPost(d.handleResumeAnalyze))
	mux.HandleFunc("/api/resume/apply", d.guardPost(d.handleResumeApply))
	mux.HandleFunc("/api/update/apply", d.guardPost(d.handleUpdateApply))
	// v2.6: profile CRUD from the dashboard. list is read-only (GET);
	// add/rename/delete/switch mutate config.json + data dirs (POST + CSRF).
	mux.HandleFunc("/api/profile/list", d.guardGet(d.handleProfileList))
	mux.HandleFunc("/api/profile/add", d.guardPost(d.handleProfileAdd))
	mux.HandleFunc("/api/profile/rename", d.guardPost(d.handleProfileRename))
	mux.HandleFunc("/api/profile/delete", d.guardPost(d.handleProfileDelete))
	mux.HandleFunc("/api/profile/switch", d.guardPost(d.handleProfileSwitch))
	// v2.7: dashboard-native first-run setup. Geocode + hcafe-login/status are
	// read-only; hcafe-login/start + init + finalize mutate disk (POST + CSRF).
	mux.HandleFunc("/api/setup/geocode", d.guardGet(d.handleSetupGeocode))
	mux.HandleFunc("/api/setup/hcafe-login/status", d.guardGet(d.handleSetupHcafeLoginStatus))
	mux.HandleFunc("/api/setup/hcafe-login/start", d.guardPost(d.handleSetupHcafeLoginStart))
	// v4.1: persistent hiring.cafe sign-in status on the main dashboard.
	// GET reads the cached status (instant, no browser); POST runs the live
	// Playwright probe and refreshes the cache.
	mux.HandleFunc("/api/hcafe/auth", d.guardGet(d.handleHcafeAuth))
	mux.HandleFunc("/api/hcafe/auth/refresh", d.guardPost(d.handleHcafeAuthRefresh))
	// v7.3: Dice sign-in — same flow as hcafe (visible window + probe + cache).
	mux.HandleFunc("/api/setup/dice-login/status", d.guardGet(d.handleDiceLoginStatus))
	mux.HandleFunc("/api/setup/dice-login/start", d.guardPost(d.handleDiceLoginStart))
	mux.HandleFunc("/api/dice/auth", d.guardGet(d.handleDiceAuth))
	mux.HandleFunc("/api/dice/auth/refresh", d.guardPost(d.handleDiceAuthRefresh))
	mux.HandleFunc("/api/setup/init", d.guardPost(d.handleSetupInit))
	mux.HandleFunc("/api/setup/finalize", d.guardPost(d.handleSetupFinalize))

	d.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		if err := d.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("dashboard: serve error: %v", err)
		}
	}()

	port := d.Port()
	portFile := filepath.Join(installDir, "data", "dashboard-port.txt")
	if err := os.MkdirAll(filepath.Dir(portFile), 0o755); err == nil {
		_ = os.WriteFile(portFile, []byte(fmt.Sprintf("%d\n", port)), 0o644)
		if err := os.WriteFile(dashboardWindowTokenPath(installDir), []byte(d.csrfToken), 0o600); err != nil {
			log.Printf("dashboard: write window handoff token: %v", err)
		}
	}

	log.Printf("dashboard: listening on http://127.0.0.1:%d", port)
	return d, nil
}

func (d *dashboardServer) Port() int {
	if d == nil || d.listener == nil {
		return 0
	}
	addr, ok := d.listener.Addr().(*net.TCPAddr)
	if !ok {
		return 0
	}
	return addr.Port
}

func (d *dashboardServer) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", d.Port())
}

// Shutdown stops the HTTP server with a short grace window. Safe to call
// on a nil receiver or a never-started server.
func (d *dashboardServer) Shutdown() {
	if d == nil || d.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := d.srv.Shutdown(ctx); err != nil {
		log.Printf("dashboard: shutdown: %v", err)
	}
	// v2.4: drop the port breadcrumb on clean exit so a later double-click
	// doesn't probe a dead port. (Crash exits leave it behind — the probe in
	// openAppWindowForRunningInstance handles that case.)
	_ = os.Remove(filepath.Join(d.installDir, "data", "dashboard-port.txt"))
	_ = os.Remove(dashboardWindowTokenPath(d.installDir))
}

func (d *dashboardServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// Inject the per-process CSRF token into the page. The placeholder lives
	// in a <meta> tag; the page's JS reads it and sends it as X-AMM-Token on
	// every POST.
	page := strings.Replace(string(dashboardHTML), "__AMM_TOKEN__", d.csrfToken, 1)
	_, _ = w.Write([]byte(page))
}

func (d *dashboardServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	status := buildStatus(d.installDir)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(status)
}

// handleBatch (GET) returns the full ranked batch — all jobs with their
// matched keywords — for the dashboard's job list + "Why" popovers.
func (d *dashboardServer) handleBatch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(readFullBatch(d.installDir))
}

// handleSettings (GET) relays the node helper's editable-settings snapshot
// (yoe, salary, filters, schedule, search mode, search terms).
func (d *dashboardServer) handleSettings(w http.ResponseWriter, r *http.Request) {
	d.relayDashboardAPI(w, 15*time.Second, "settings-get")
}

// handleHistory (GET /api/history) returns the active profile's daily batch
// snapshots (data/profiles/<active>/batch-history.json, written by
// daily-batch on every run) for the dashboard's Trends view + search-term
// leaderboard. Missing file → ok with empty days. v4.6.
func (d *dashboardServer) handleHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	out := struct {
		OK   bool              `json:"ok"`
		Days []json.RawMessage `json:"days"`
	}{OK: true, Days: []json.RawMessage{}}
	if active := activeProfileSlug(d.installDir); active != "" {
		if data, err := os.ReadFile(filepath.Join(d.installDir, "data", "profiles", active, "batch-history.json")); err == nil {
			var hist struct {
				Days []json.RawMessage `json:"days"`
			}
			if json.Unmarshal(data, &hist) == nil && hist.Days != nil {
				out.Days = hist.Days
			}
		}
	}
	_ = json.NewEncoder(w).Encode(out)
}

// archiveIDRx mirrors scripts/batch-archive.mjs ARCHIVE_ID_RX — the only ids
// either layer will touch on disk (path-traversal guard).
var archiveIDRx = regexp.MustCompile(`^batch-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}$`)

// handleArchiveList (GET /api/archive) returns the active profile's previous
// scrapes index (data/profiles/<active>/batch-archive/index.json, written by
// daily-batch on every run; 30-day retention). Missing file → ok with empty
// archives — same shape rule as handleHistory. v7.2.
func (d *dashboardServer) handleArchiveList(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	out := struct {
		OK       bool              `json:"ok"`
		Archives []json.RawMessage `json:"archives"`
	}{OK: true, Archives: []json.RawMessage{}}
	if active := activeProfileSlug(d.installDir); active != "" {
		if data, err := os.ReadFile(filepath.Join(d.installDir, "data", "profiles", active, "batch-archive", "index.json")); err == nil {
			var idx struct {
				Archives []json.RawMessage `json:"archives"`
			}
			if json.Unmarshal(data, &idx) == nil && idx.Archives != nil {
				out.Archives = idx.Archives
			}
		}
	}
	_ = json.NewEncoder(w).Encode(out)
}

// handleArchiveGet (GET /api/archive/batch?id=batch-…) returns one archived
// batch (full jobs) for the dashboard's Previous scrapes viewer. v7.2.
func (d *dashboardServer) handleArchiveGet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	id := r.URL.Query().Get("id")
	if !archiveIDRx.MatchString(id) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"ok":false,"error":"bad archive id"}`))
		return
	}
	active := activeProfileSlug(d.installDir)
	if active == "" {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ok":false,"error":"no active profile"}`))
		return
	}
	data, err := os.ReadFile(filepath.Join(d.installDir, "data", "profiles", active, "batch-archive", id+".json"))
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ok":false,"error":"That archived scrape is no longer available."}`))
		return
	}
	_, _ = w.Write([]byte(`{"ok":true,"batch":`))
	_, _ = w.Write(data)
	_, _ = w.Write([]byte(`}`))
}

// activeProfileSlug reads config.json's active_profile ("" when unreadable).
func activeProfileSlug(installDir string) string {
	data, err := os.ReadFile(filepath.Join(installDir, "config.json"))
	if err != nil {
		return ""
	}
	var cfg struct {
		ActiveProfile string `json:"active_profile"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return ""
	}
	return cfg.ActiveProfile
}

// handleFavicon serves the AMM logo so the app window shows the brand icon.
func (d *dashboardServer) handleFavicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=86400")
	_, _ = w.Write(logoPNG)
}

// handleExport (GET /api/export?format=txt|csv) serves the minimal batch
// export — number · job title · apply link — built on demand by
// scripts/export-batch.mjs from the active profile's last-batch.json.
// v2.4: replaces the old jobs(<date>).txt passthrough; the CSV variant
// opens straight in Excel. Logic stays in Node (execDashboardAPI) per the
// never-reimplement-in-Go rule.
func (d *dashboardServer) handleExport(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "csv" && format != "csv-simple" && format != "xlsx" {
		format = "txt"
	}
	// v7.2: &archive=batch-… exports a previous scrape instead of the live
	// batch. Validate here too so garbage never reaches the exec layer.
	args := []string{"export", format}
	if scope := r.URL.Query().Get("catalog"); scope != "" {
		if format != "xlsx" && format != "csv-simple" {
			format = "csv"
		}
		options, _ := json.Marshal(map[string]string{"scope": scope, "keyword": r.URL.Query().Get("keyword"), "search": r.URL.Query().Get("search"), "band": r.URL.Query().Get("band"), "run": r.URL.Query().Get("run"), "day": r.URL.Query().Get("day")})
		args = []string{"smart-export", format, string(options)}
	}
	if id := r.URL.Query().Get("archive"); id != "" {
		if !archiveIDRx.MatchString(id) {
			http.Error(w, "bad archive id", http.StatusBadRequest)
			return
		}
		args = append(args, id)
	}
	out, err := d.execDashboardAPI(20*time.Second, args...)
	if err != nil {
		http.Error(w, "Export failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	var res struct {
		OK            bool   `json:"ok"`
		Error         string `json:"error"`
		Filename      string `json:"filename"`
		Content       string `json:"content"`
		ContentBase64 string `json:"contentBase64"` // xlsx (binary) rides base64
	}
	if jsonErr := json.Unmarshal(out, &res); jsonErr != nil || !res.OK {
		msg := res.Error
		if msg == "" {
			msg = "No batch yet — run a scrape first."
		}
		http.Error(w, msg, http.StatusNotFound)
		return
	}
	var body []byte
	mime := "text/plain; charset=utf-8"
	switch format {
	case "xlsx":
		mime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		decoded, decErr := base64.StdEncoding.DecodeString(res.ContentBase64)
		if decErr != nil {
			http.Error(w, "Export failed: bad xlsx payload", http.StatusInternalServerError)
			return
		}
		body = decoded
	case "csv", "csv-simple":
		mime = "text/csv; charset=utf-8"
		body = []byte(res.Content)
	default:
		body = []byte(res.Content)
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", `attachment; filename="`+res.Filename+`"`)
	_, _ = w.Write(body)
}

// --- Status aggregation (pure, testable) ---

type statusResponse struct {
	Wrapper    wrapperInfo   `json:"wrapper"`
	Bot        botInfo       `json:"bot"`
	Telegram   telegramInfo  `json:"telegram"`
	Profile    profileInfo   `json:"profile"`
	LastBatch  lastBatchInfo `json:"lastBatch"`
	NeedsSetup bool          `json:"needsSetup"` // v2.7: gates the dashboard's setup panel
	// v4.0: outcome of the most recent scrape (data/scrape-status.json,
	// written by daily-batch on every exit path) + whether one is running
	// right now (data/scrape.lock freshness). Powers the red failure banner
	// and the progress bar for runs started outside this page.
	LastScrape      *scrapeStatusInfo `json:"lastScrape"`
	KeywordProgress *keywordProgress  `json:"keywordProgress,omitempty"`
	ScrapeRunning   bool              `json:"scrapeRunning"`
	Now             string            `json:"now"`
}

type keywordProgress struct {
	Profile string `json:"profile"`
	Keyword string `json:"keyword"`
	Pages   int    `json:"pages"`
	Jobs    int    `json:"jobs"`
}

type scrapeStatusInfo struct {
	OK       bool   `json:"ok"`
	At       string `json:"at"`
	Error    string `json:"error,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Profile  string `json:"profile,omitempty"`
	JobCount int    `json:"jobCount,omitempty"`
}

// readScrapeStatusInto loads data/scrape-status.json (missing/malformed →
// LastScrape stays nil) and probes data/scrape.lock: proper-lockfile
// refreshes the lock dir's mtime while a scrape holds it, so a lock touched
// within the last 90s means a scrape is running right now.
func readScrapeStatusInto(installDir string, now time.Time, out *statusResponse) {
	if data, err := os.ReadFile(filepath.Join(installDir, "data", "scrape-status.json")); err == nil {
		var st scrapeStatusInfo
		if json.Unmarshal(data, &st) == nil && st.At != "" {
			out.LastScrape = &st
		}
	}
	if fi, err := os.Stat(filepath.Join(installDir, "data", "scrape.lock.lock")); err == nil {
		if now.Sub(fi.ModTime()) < 90*time.Second {
			out.ScrapeRunning = true
			var progress keywordProgress
			data, err := os.ReadFile(filepath.Join(installDir, "data", "keyword-progress.json"))
			if err == nil && json.Unmarshal(data, &progress) == nil && progress.Profile == out.Profile.Active {
				out.KeywordProgress = &progress
			}
		}
	}
}

type wrapperInfo struct {
	Version    string `json:"version"`
	Pid        int    `json:"pid"`
	InstallDir string `json:"installDir"`
}

type botInfo struct {
	// State is one of: "alive", "stale", "dead", "unknown".
	// Thresholds mirror scripts/watchdog.mjs and wrapper/tray.go.
	State               string `json:"state"`
	Pid                 int    `json:"pid"`
	Version             string `json:"version"`
	StartedAt           string `json:"startedAt"`
	LastHeartbeatAgeSec int64  `json:"lastHeartbeatAgeSec"`
	UptimeSec           int64  `json:"uptimeSec"`
	LastHeartbeatTs     string `json:"lastHeartbeatTs"`
}

type telegramInfo struct {
	Enabled             bool `json:"enabled"` // v2.1: token present in .env
	Connected           bool `json:"connected"`
	LastPollOk          bool `json:"lastPollOk"`
	ConsecutiveFailures int  `json:"consecutiveFailures"`
}

type profileInfo struct {
	Active string   `json:"active"`
	All    []string `json:"all"`
}

type lastBatchInfo struct {
	Available   bool            `json:"available"`
	Date        string          `json:"date"`
	Profile     string          `json:"profile"`
	GeneratedAt string          `json:"generatedAt"`
	Mode        string          `json:"mode,omitempty"`
	Keyword     string          `json:"keyword,omitempty"`
	JobCount    int             `json:"jobCount"`
	Jobs        []batchJob      `json:"jobs"`
	Funnel      json.RawMessage `json:"funnel,omitempty"` // v4.1: raw funnel object for the dashboard breakdown
}

type batchJob struct {
	Idx                int             `json:"idx"`
	Title              string          `json:"title"`
	Company            string          `json:"company"`
	Yoe                *int            `json:"yoe"`
	MatchPct           int             `json:"matchPct"`
	Score              int             `json:"score"`
	Query              string          `json:"q"`
	Matched            []string        `json:"matched"` // v2.1: CV keywords that matched — powers "Why"
	DirectURL          string          `json:"directUrl"`
	ApplyRedirectURL   string          `json:"applyRedirectUrl,omitempty"`
	ViewURL            string          `json:"viewjobUrl"`
	SalaryK            int             `json:"salaryK"` // v4.6: parsed salary in $K (0 = unknown); shown on the dashboard
	Src                string          `json:"src"`     // v7.3: job source (hcafe/dice/greenhouse/lever/ashby)
	CardPct            *int            `json:"cardPct,omitempty"`
	JDPct              *int            `json:"jdPct,omitempty"`
	AIPct              *int            `json:"aiPct,omitempty"`
	AIReason           string          `json:"aiReason,omitempty"`
	AISub              json.RawMessage `json:"aiSub,omitempty"`
	Missing            []string        `json:"missing"`
	CoveragePct        *int            `json:"coveragePct,omitempty"`
	RolePct            *int            `json:"rolePct,omitempty"`
	RequirementCount   int             `json:"requirementCount"`
	MatchConfidence    *int            `json:"matchConfidence,omitempty"`
	YearsRequired      int             `json:"yearsRequired,omitempty"`
	CareerYears        int             `json:"careerYears,omitempty"`
	DescriptionQuality string          `json:"descriptionQuality,omitempty"`
}

// dashboardJobLimit caps how many jobs from last-batch.json appear on the
// page. The full batch arrives in Telegram; the dashboard is a glance.
const dashboardJobLimit = 10

// buildStatus is pure given (installDir, now). Reads heartbeat.json,
// config.json, and data/profiles/<active>/last-batch.json. Missing or
// malformed files leave their section in its zero/unknown state — never
// panics, never errors out. Designed so the same fn drives both the HTTP
// handler and the unit tests.
func buildStatus(installDir string) statusResponse {
	return buildStatusAt(installDir, time.Now())
}

func buildStatusAt(installDir string, now time.Time) statusResponse {
	out := statusResponse{
		Wrapper: wrapperInfo{
			Version:    AMMVersion,
			Pid:        os.Getpid(),
			InstallDir: installDir,
		},
		Bot:       botInfo{State: "unknown"},
		Telegram:  telegramInfo{},
		Profile:   profileInfo{All: []string{}},
		LastBatch: lastBatchInfo{Jobs: []batchJob{}},
		Now:       now.UTC().Format(time.RFC3339),
	}

	readHeartbeatInto(installDir, now, &out)
	readConfigInto(installDir, &out)
	readLastBatchInto(installDir, out.Profile.Active, &out)
	readScrapeStatusInto(installDir, now, &out)

	// v2.1: Telegram is optional; the page shows enabled/disabled + a setup
	// panel. "Connected" still requires an alive, polling bot.
	out.Telegram.Enabled = telegramEnabled(installDir)

	// v2.7: mirrors wrapper/main.go#isSetUp. The client reads this to decide
	// whether to render the first-run setup panel over the normal dashboard.
	out.NeedsSetup = !isSetUp(installDir)

	return out
}

func readHeartbeatInto(installDir string, now time.Time, out *statusResponse) {
	data, err := os.ReadFile(filepath.Join(installDir, "data", "heartbeat.json"))
	if err != nil {
		return
	}
	var hb struct {
		Ts                  string `json:"ts"`
		Pid                 int    `json:"pid"`
		Version             string `json:"version"`
		StartedAt           string `json:"startedAt"`
		LastPollOk          bool   `json:"lastPollOk"`
		ConsecutiveFailures int    `json:"consecutiveFailures"`
	}
	if err := json.Unmarshal(data, &hb); err != nil || hb.Ts == "" {
		return
	}

	out.Bot.Pid = hb.Pid
	out.Bot.Version = hb.Version
	out.Bot.StartedAt = hb.StartedAt
	out.Bot.LastHeartbeatTs = hb.Ts

	if ts := parseAnyRFC3339(hb.Ts); !ts.IsZero() {
		age := now.Sub(ts)
		out.Bot.LastHeartbeatAgeSec = int64(age.Seconds())
		switch {
		case age < heartbeatFreshThreshold:
			out.Bot.State = "alive"
		case age < heartbeatStaleThreshold:
			out.Bot.State = "stale"
		default:
			out.Bot.State = "dead"
		}
	}
	if started := parseAnyRFC3339(hb.StartedAt); !started.IsZero() {
		out.Bot.UptimeSec = int64(now.Sub(started).Seconds())
	}

	out.Telegram.LastPollOk = hb.LastPollOk
	out.Telegram.ConsecutiveFailures = hb.ConsecutiveFailures
	// "Connected" means the last poll round-tripped AND the bot itself is
	// still considered alive. A stale-heartbeat bot might have a lastPollOk
	// from 11 minutes ago — that's not "connected" anymore.
	out.Telegram.Connected = hb.LastPollOk && out.Bot.State == "alive"
}

func readConfigInto(installDir string, out *statusResponse) {
	data, err := os.ReadFile(filepath.Join(installDir, "config.json"))
	if err != nil {
		return
	}
	var cfg struct {
		ActiveProfile string                     `json:"active_profile"`
		Profiles      map[string]json.RawMessage `json:"profiles"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return
	}
	out.Profile.Active = cfg.ActiveProfile
	for k := range cfg.Profiles {
		out.Profile.All = append(out.Profile.All, k)
	}
	sort.Strings(out.Profile.All)
}

func readLastBatchInto(installDir, activeProfile string, out *statusResponse) {
	if activeProfile == "" {
		return
	}
	lbPath := filepath.Join(installDir, "data", "profiles", activeProfile, "last-batch.json")
	data, err := os.ReadFile(lbPath)
	if err != nil {
		return
	}
	var lb struct {
		Date        string            `json:"date"`
		Profile     string            `json:"profile"`
		GeneratedAt string            `json:"generatedAt"`
		Mode        string            `json:"mode"`
		Keyword     string            `json:"keyword"`
		Jobs        []json.RawMessage `json:"jobs"`
		Funnel      json.RawMessage   `json:"funnel"`
	}
	if err := json.Unmarshal(data, &lb); err != nil {
		return
	}
	out.LastBatch.Available = true
	out.LastBatch.Date = lb.Date
	out.LastBatch.Profile = lb.Profile
	out.LastBatch.GeneratedAt = lb.GeneratedAt
	out.LastBatch.Mode = lb.Mode
	out.LastBatch.Keyword = lb.Keyword
	out.LastBatch.JobCount = len(lb.Jobs)
	out.LastBatch.Funnel = lb.Funnel

	out.LastBatch.Jobs = parseBatchJobs(lb.Jobs, dashboardJobLimit)
}

// parseBatchJobs decodes raw last-batch.json job entries into batchJobs.
// limit <= 0 returns all of them (the /api/batch full list); a positive
// limit caps the count (the /api/status glance).
func parseBatchJobs(raw []json.RawMessage, limit int) []batchJob {
	n := len(raw)
	if limit > 0 && limit < n {
		n = limit
	}
	jobs := make([]batchJob, 0, n)
	for i := 0; i < n; i++ {
		var j struct {
			Idx                int             `json:"idx"`
			Title              string          `json:"title"`
			Company            string          `json:"company"`
			Yoe                *int            `json:"yoe"`
			MatchPct           int             `json:"matchPct"`
			Score              float64         `json:"score"`
			Query              string          `json:"q"`
			Matched            []string        `json:"matched"`
			DirectURL          string          `json:"directUrl"`
			ApplyRedirectURL   string          `json:"applyRedirectUrl,omitempty"`
			ViewURL            string          `json:"viewjobUrl"`
			SalaryK            int             `json:"salaryK"`
			Src                string          `json:"src"`
			CardPct            *int            `json:"cardPct"`
			JDPct              *int            `json:"jdPct"`
			AIPct              *int            `json:"aiPct"`
			AIReason           string          `json:"aiReason"`
			AISub              json.RawMessage `json:"aiSub"`
			Missing            []string        `json:"missing"`
			CoveragePct        *int            `json:"coveragePct"`
			RolePct            *int            `json:"rolePct"`
			RequirementCount   int             `json:"requirementCount"`
			MatchConfidence    *int            `json:"matchConfidence"`
			YearsRequired      int             `json:"yearsRequired"`
			CareerYears        int             `json:"careerYears"`
			DescriptionQuality string          `json:"descriptionQuality"`
		}
		if err := json.Unmarshal(raw[i], &j); err != nil {
			continue
		}
		if j.Matched == nil {
			j.Matched = []string{}
		}
		if j.Missing == nil {
			j.Missing = []string{}
		}
		jobs = append(jobs, batchJob{
			Idx:              j.Idx,
			Title:            j.Title,
			Company:          j.Company,
			Yoe:              j.Yoe,
			MatchPct:         j.MatchPct,
			Score:            int(j.Score),
			Query:            j.Query,
			Matched:          j.Matched,
			DirectURL:        j.DirectURL,
			ApplyRedirectURL: j.ApplyRedirectURL,
			ViewURL:          j.ViewURL,
			SalaryK:          j.SalaryK,
			Src:              j.Src,
			CardPct:          j.CardPct,
			JDPct:            j.JDPct,
			AIPct:            j.AIPct,
			AIReason:         j.AIReason,
			AISub:            j.AISub,
			Missing:          j.Missing,
			CoveragePct:      j.CoveragePct,
			RolePct:          j.RolePct,
			RequirementCount: j.RequirementCount,
			MatchConfidence:  j.MatchConfidence,
		})
	}
	return jobs
}

// readFullBatch returns the entire active-profile batch (all jobs, with
// matched keywords) for GET /api/batch. Empty result when no batch exists.
func readFullBatch(installDir string) lastBatchInfo {
	info := lastBatchInfo{Jobs: []batchJob{}}
	active := activeProfileSlug(installDir)
	if active == "" {
		return info
	}
	data, err := os.ReadFile(filepath.Join(installDir, "data", "profiles", active, "last-batch.json"))
	if err != nil {
		return info
	}
	var lb struct {
		Date        string            `json:"date"`
		Profile     string            `json:"profile"`
		GeneratedAt string            `json:"generatedAt"`
		Mode        string            `json:"mode"`
		Keyword     string            `json:"keyword"`
		Jobs        []json.RawMessage `json:"jobs"`
		Funnel      json.RawMessage   `json:"funnel"`
	}
	if json.Unmarshal(data, &lb) != nil {
		return info
	}
	info.Available = true
	info.Date = lb.Date
	info.Profile = lb.Profile
	info.GeneratedAt = lb.GeneratedAt
	info.Mode = lb.Mode
	info.Keyword = lb.Keyword
	info.JobCount = len(lb.Jobs)
	info.Jobs = parseBatchJobs(lb.Jobs, 0)
	info.Funnel = lb.Funnel
	return info
}

// readArchivedFullBatch returns one immutable snapshot for Open All. The caller
// validates archiveID before this function joins it into a path.
func readArchivedFullBatch(installDir, archiveID string) lastBatchInfo {
	info := lastBatchInfo{Jobs: []batchJob{}}
	if !archiveIDRx.MatchString(archiveID) {
		return info
	}
	active := activeProfileSlug(installDir)
	if active == "" {
		return info
	}
	data, err := os.ReadFile(filepath.Join(installDir, "data", "profiles", active, "batch-archive", archiveID+".json"))
	if err != nil {
		return info
	}
	var lb struct {
		Date        string            `json:"date"`
		Profile     string            `json:"profile"`
		GeneratedAt string            `json:"generatedAt"`
		Mode        string            `json:"mode"`
		Keyword     string            `json:"keyword"`
		Jobs        []json.RawMessage `json:"jobs"`
		Funnel      json.RawMessage   `json:"funnel"`
	}
	if json.Unmarshal(data, &lb) != nil {
		return info
	}
	info.Available = true
	info.Date = lb.Date
	info.Profile = lb.Profile
	info.GeneratedAt = lb.GeneratedAt
	info.Mode = lb.Mode
	info.Keyword = lb.Keyword
	info.JobCount = len(lb.Jobs)
	info.Jobs = parseBatchJobs(lb.Jobs, 0)
	info.Funnel = lb.Funnel
	return info
}

// parseAnyRFC3339 accepts both nanosecond and second-precision ISO8601.
// The bot writes nanosecond precision; older heartbeats might be RFC3339.
func parseAnyRFC3339(s string) time.Time {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Time{}
}
