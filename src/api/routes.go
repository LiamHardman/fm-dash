package main

import (
	"errors"
	"net/http"
	"net/http/pprof"
	"path/filepath"
	"time"
)

// registerRoutes adds every public route to mux. nginx passes all of /api/ on, so anything
// registered here is reachable from the internet: diagnostics belong in registerDebugRoutes.
func registerRoutes(mux *http.ServeMux) {
	llm := newRateLimiter(llmRequestsPerMinute())

	mux.Handle("/", wrapHandler(http.HandlerFunc(indexHandler), "index"))
	mux.Handle("/public/", http.StripPrefix("/public/", http.FileServer(http.Dir("./public"))))
	// Probes: unwrapped, so they add no spans.
	mux.Handle("/api/health", http.HandlerFunc(healthHandler))
	mux.Handle("/api/ready", http.HandlerFunc(readyHandler))
	mux.Handle("/api/upload", wrapHandler(http.HandlerFunc(uploadHandler), "upload"))
	mux.Handle("/api/dataset-status/", wrapHandler(http.HandlerFunc(datasetStatusHandler), "dataset-status"))
	mux.Handle("/api/upload/preflight", wrapHandler(http.HandlerFunc(uploadPreflightHandler), "upload-preflight"))
	mux.Handle("/api/players/", wrapHandler(http.HandlerFunc(playerDataHandler), "player-data"))
	mux.Handle("/api/dataset-summary/", wrapHandler(http.HandlerFunc(datasetSummaryHandler), "dataset-summary"))
	mux.Handle("/api/player-query/", wrapHandler(http.HandlerFunc(playerQueryHandler), "player-query"))
	mux.Handle("/api/scouting/", wrapHandler(http.HandlerFunc(scoutingHandler), "scouting"))
	mux.Handle("/api/save-analysis/", wrapHandler(http.HandlerFunc(saveAnalysisHandler), "save-analysis"))
	mux.Handle("/api/performance-players/", wrapHandler(http.HandlerFunc(performancePlayersHandler), "performance-players"))
	mux.Handle("/api/similar-players/", wrapHandler(http.HandlerFunc(similarPlayersHandler), "similar-players"))
	mux.Handle("/api/world-xi/", wrapHandler(http.HandlerFunc(worldXiHandler), "world-xi"))
	mux.Handle("/api/roles", wrapHandler(http.HandlerFunc(cachedRolesHandler), "roles"))
	mux.Handle("/api/leagues/", wrapHandler(http.HandlerFunc(leaguesHandler), "leagues"))
	mux.Handle("/api/top-leagues/", wrapHandler(http.HandlerFunc(topLeaguesHandler), "top-leagues"))
	mux.Handle("/api/league-tables/", wrapHandler(http.HandlerFunc(leagueTablesHandler), "league-tables"))
	mux.Handle("/api/divisions/", wrapHandler(http.HandlerFunc(divisionsHandler), "divisions"))
	mux.Handle("/api/teams/", wrapHandler(http.HandlerFunc(teamsHandler), "teams"))
	mux.Handle("/api/top-teams/", wrapHandler(http.HandlerFunc(topTeamsHandler), "top-teams"))
	mux.Handle("/api/nations-summary/", wrapHandler(http.HandlerFunc(nationsSummaryHandler), "nations-summary"))
	mux.Handle("/api/percentiles/", wrapHandler(http.HandlerFunc(percentilesHandler), "percentiles"))
	mux.Handle("/api/player-percentiles/", wrapHandler(http.HandlerFunc(playerPercentilesHandler), "player-percentiles"))
	mux.Handle("/api/player-standing/", wrapHandler(http.HandlerFunc(playerStandingHandler), "player-standing"))
	mux.Handle("/api/percentiles-status/", wrapHandler(http.HandlerFunc(percentilesStatusHandler), "percentiles-status"))
	mux.Handle("/api/search/", wrapHandler(http.HandlerFunc(searchHandler), "search"))
	mux.Handle("/api/config", wrapHandler(http.HandlerFunc(cachedConfigHandler), "config"))
	mux.Handle("/api/bargain-hunter/", wrapHandler(http.HandlerFunc(bargainHunterHandler), "bargain-hunter"))
	mux.Handle("/api/who-to-sign/", wrapHandler(llm.limit(http.HandlerFunc(whoToSignHandler)), "who-to-sign"))
	mux.Handle("/api/managed-team/", wrapHandler(http.HandlerFunc(managedTeamHandler), "managed-team"))
	mux.Handle("/api/scout-report-stars/", wrapHandler(http.HandlerFunc(scoutReportStarsHandler), "scout-report-stars"))
	mux.Handle("/api/scout-report/", wrapHandler(llm.limit(http.HandlerFunc(scoutReportHandler)), "scout-report"))
	mux.Handle("/api/scout-reports/", wrapHandler(http.HandlerFunc(scoutReportsBookHandler), "scout-reports-book"))
	mux.Handle("/api/player-images/", wrapHandler(llm.limit(http.HandlerFunc(playerImagesHandler)), "player-images"))
	mux.Handle("/api/chatbot/", wrapHandler(llm.limit(http.HandlerFunc(chatbotHandler)), "chatbot"))
	mux.Handle("/api/llm/models", wrapHandler(llm.limit(http.HandlerFunc(llmModelsHandler)), "llm-models"))

	// API endpoint for serving player face images
	mux.Handle("/api/faces", wrapHandler(http.HandlerFunc(facesHandler), "faces"))

	// API endpoint for serving team logo images
	mux.Handle("/api/logos", wrapHandler(http.HandlerFunc(logosHandler), "logos"))

	// API endpoint for team name to ID matching
	mux.Handle("/api/team-match", wrapHandler(http.HandlerFunc(teamMatchHandler), "team-match"))

	// API endpoint for resolving a club name to logo display metadata
	mux.Handle("/api/club-logo/resolve", wrapHandler(http.HandlerFunc(clubLogoResolveHandler), "club-logo-resolve"))

	// API endpoint for managing user-confirmed/rejected club logo overrides
	mux.Handle("/api/club-logo/overrides", wrapHandler(http.HandlerFunc(clubLogoOverridesHandler), "club-logo-overrides"))

	// API endpoint for cache operations (nation ratings, etc.)
	mux.Handle("/api/cache/", wrapHandler(http.HandlerFunc(cacheHandler), "cache"))

	// API endpoint for cache status and monitoring
	mux.Handle("/api/cache-status", wrapHandler(http.HandlerFunc(cacheStatusHandler), "cache-status"))

	// API endpoint for detailed player stats
	mux.Handle("/api/fullplayerstats/", wrapHandler(http.HandlerFunc(fullPlayerStatsHandler), "full-player-stats"))
	mux.Handle("/api/nation-top-players/", wrapHandler(http.HandlerFunc(nationTopPlayersHandler), "nation-top-players"))
	mux.Handle("/api/team-data/", wrapHandler(http.HandlerFunc(teamDataHandler), "team-data"))
	mux.Handle("/api/save-import/timings", wrapHandler(http.HandlerFunc(saveImportTimingsHandler), "save-import-timings"))
	mux.Handle("/api/career-history/", wrapHandler(http.HandlerFunc(careerHistoryHandler), "career-history"))

	// API endpoint for finding player upgrades
	mux.Handle("/api/upgrade-finder", wrapHandler(http.HandlerFunc(upgradeFinderHandler), "upgrade-finder"))

	// API endpoint for performance data
	mux.Handle("/api/performance/", wrapHandler(http.HandlerFunc(performanceDataHandler), "performance-data"))

	// API endpoint for exporting complete dataset data
	mux.Handle("/api/export/", wrapHandler(http.HandlerFunc(exportDataHandler), "export-data"))

	// API endpoint for persisting per-dataset wishlists
	mux.Handle("/api/wishlists/", wrapHandler(http.HandlerFunc(wishlistHandler), "wishlists"))
	// API endpoint for installation-level, cross-dataset shortlists
	mux.Handle("/api/shortlists", wrapHandler(http.HandlerFunc(shortlistsHandler), "shortlists"))
	mux.Handle("/api/profile/validate-backup", wrapHandler(http.HandlerFunc(profileBackupValidateHandler), "profile-backup-validation"))
	mux.Handle("/api/profile/player-references", wrapHandler(http.HandlerFunc(playerReferencesHandler), "player-references"))
	// API endpoint for installation-level saved filter recipes
	mux.Handle("/api/saved-searches", wrapHandler(http.HandlerFunc(savedSearchesHandler), "saved-searches"))
	mux.Handle("/api/colour-sets/", wrapHandler(http.HandlerFunc(colourSetsHandler), "colour-sets"))

	// API endpoint for multi-snapshot player progression analysis
	mux.Handle("/api/progression/analyze", wrapHandler(http.HandlerFunc(progressionAnalyzeHandler), "progression-analyze"))
	mux.Handle("/api/progression/projects", wrapHandler(http.HandlerFunc(progressionProjectsHandler), "progression-projects"))
}

// indexHandler serves the frontend when no web server is in front of the API.
func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(".", "public", "index.html"))
}

// registerDebugRoutes adds the diagnostic endpoints to the debug server's mux. They are bare:
// pprof writes its own gzip and must not pass through CompressionMiddleware.
func registerDebugRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/debug/player", debugPlayerDataHandler)
	mux.HandleFunc("/api/debug/memory/analysis", memoryProfileHandler)
	mux.HandleFunc("/api/debug/memory/snapshot", memorySnapshotHandler)
	mux.HandleFunc("/api/debug/memory/gc", garbageCollectHandler)
	mux.HandleFunc("/api/debug/memory/optimize", advancedOptimizationHandler)
	mux.HandleFunc("/api/memory-optimization", GetMemoryOptimizationHandler())

	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	for _, profile := range []string{"heap", "allocs", "goroutine", "block", "mutex"} {
		mux.Handle("/debug/pprof/"+profile, pprof.Handler(profile))
	}
}

// startDebugServer serves the diagnostic endpoints on DEBUG_PORT, which neither nginx nor the
// Kubernetes Service exposes. Reach it with kubectl port-forward.
func startDebugServer() {
	mux := http.NewServeMux()
	registerDebugRoutes(mux)
	server := &http.Server{
		Addr:              ":" + getEnvWithDefault("DEBUG_PORT", defaultDebugPort),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		LogInfo("Debug server listening on %s", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			LogWarn("Debug server stopped: %v", err)
		}
	}()
}

const defaultDebugPort = "8092"
