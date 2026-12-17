package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aj9599/zev-billing/backend/config"
	"github.com/aj9599/zev-billing/backend/database"
	"github.com/aj9599/zev-billing/backend/handlers"
	"github.com/aj9599/zev-billing/backend/middleware"
	"github.com/aj9599/zev-billing/backend/remoteproto"
	"github.com/aj9599/zev-billing/backend/services"
	"github.com/gorilla/mux"
	"github.com/rs/cors"
)

var dataCollector *services.DataCollector
var autoBillingScheduler *services.AutoBillingScheduler
var deviceController *services.DeviceController

// Update status tracking
type UpdateStatus struct {
	mu       sync.RWMutex
	Phase    string `json:"phase"` // "idle", "queued", "waiting", "updating", "error", "done"
	Message  string `json:"message"`
	Progress int    `json:"progress"` // 0-100
	Error    string `json:"error"`
}

var updateStatus = &UpdateStatus{Phase: "idle"}

func (us *UpdateStatus) set(phase, message string, progress int) {
	us.mu.Lock()
	defer us.mu.Unlock()
	us.Phase = phase
	us.Message = message
	us.Progress = progress
	if phase != "error" {
		us.Error = ""
	}
}

func (us *UpdateStatus) setError(message string) {
	us.mu.Lock()
	defer us.mu.Unlock()
	us.Phase = "error"
	us.Error = message
	us.Message = "Update failed"
}

func (us *UpdateStatus) toJSON() map[string]interface{} {
	us.mu.RLock()
	defer us.mu.RUnlock()
	return map[string]interface{}{
		"phase":    us.Phase,
		"message":  us.Message,
		"progress": us.Progress,
		"error":    us.Error,
	}
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("PANIC RECOVERED: %v", err)
				log.Printf("Stack trace: %s", debug.Stack())

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{
					"error": "Internal server error",
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// maxBodyBytes caps request bodies (10 MB) so a malicious or buggy client can't
// exhaust memory with a huge/streamed payload. Generous enough for CSV imports.
const maxBodyBytes = 10 << 20

func bodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// statusRecorder remembers the status code a handler wrote.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// slowRequestThreshold: requests faster than this that succeed are not logged.
const slowRequestThreshold = 2 * time.Second

// loggingMiddleware logs only failed (status >= 400) or slow requests. Logging
// every request twice wrote thousands of lines an hour to the Pi's SD card
// (the dashboard polls several endpoints); set LOG_ALL_REQUESTS=1 to log all.
func loggingMiddleware(next http.Handler) http.Handler {
	logAll := os.Getenv("LOG_ALL_REQUESTS") == "1"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		elapsed := time.Since(start)
		if logAll || rec.status >= 400 || elapsed >= slowRequestThreshold {
			log.Printf("[%s] %s %s from %s -> %d in %v",
				r.Method, r.URL.Path, r.URL.RawQuery, r.RemoteAddr, rec.status, elapsed)
		}
	})
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Printf("Starting ZEV Billing System, %s", currentVersion().Label)

	cfg := config.Load()

	db, err := database.InitDB(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	if err := database.RunMigrations(db); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	dataCollector = services.NewDataCollector(db)
	billingService := services.NewBillingService(db)
	pdfGenerator := services.NewPDFGenerator(db)
	licenseService := services.NewLicenseService(db, cfg.LicensePublicKey, cfg.LicenseActivationURL)
	autoBillingScheduler = services.NewAutoBillingScheduler(db, billingService, pdfGenerator)
	autoBillingScheduler.SetLicenseService(licenseService)
	emailAlerter := services.NewEmailAlerter(db)
	autoBillingScheduler.SetEmailAlerter(emailAlerter)
	deviceController = services.NewDeviceController(db, dataCollector)
	backupScheduler := services.NewBackupScheduler(db, cfg.BackupHour, cfg.BackupRetention)

	// Built-in MQTT broker (Settings › Verbindungen); started before the
	// collectors so MQTT meters pointing at it connect on the first try.
	mqttBroker := services.NewMQTTBroker(db)
	if err := services.EnsureConnectionTables(db); err != nil {
		log.Printf("WARNING: connection tables: %v", err)
	}
	mqttBroker.Start()
	defer mqttBroker.Stop()
	mqttMonitor := services.NewMQTTMonitor(db, mqttBroker)

	go dataCollector.Start()
	go autoBillingScheduler.Start()
	go emailAlerter.Start()
	go deviceController.Start()
	go licenseService.StartRefresher()
	services.StartHealthHistoryCollector(db)
	services.StartMaintenance(db)
	if cfg.BackupEnabled {
		go backupScheduler.Start()
	}

	// Initialize all handlers
	authHandler := handlers.NewAuthHandler(db, cfg.JWTSecret)
	userHandler := handlers.NewUserHandler(db)
	buildingHandler := handlers.NewBuildingHandler(db)
	meterHandler := handlers.NewMeterHandler(db, dataCollector)
	chargerHandler := handlers.NewChargerHandler(db, dataCollector)
	deviceHandler := handlers.NewDeviceHandler(db, deviceController)
	billingHandler := handlers.NewBillingHandler(db, billingService, pdfGenerator)
	autoBillingHandler := handlers.NewAutoBillingHandler(db, autoBillingScheduler)
	dashboardHandler := handlers.NewDashboardHandler(db, dataCollector)
	exportHandler := handlers.NewExportHandler(db)
	webhookHandler := handlers.NewWebhookHandler(db)
	sharedMeterHandler := handlers.NewSharedMeterHandler(db)
	customItemHandler := handlers.NewCustomItemHandler(db)
	emailAlertHandler := handlers.NewEmailAlertHandler(db, emailAlerter)
	billLayoutHandler := handlers.NewBillLayoutHandler(db)
	licenseHandler := handlers.NewLicenseHandler(licenseService)
	portalHandler := handlers.NewPortalHandler(db, cfg.JWTSecret)
	connectionsHandler := handlers.NewConnectionsHandler(db, dataCollector, mqttBroker, mqttMonitor)

	// Remote access via the mein-zev.ch portal (tunnel + gateway + heartbeat).
	remoteAccess := services.NewRemoteAccessService(db, cfg.JWTSecret, filepath.Dir(cfg.DatabasePath),
		licenseService.DeviceID,
		func() string { return currentVersion().Label },
		dashboardHandler.LiveTotals)
	emailAlerter.SetPortalMailer(remoteAccess)
	remoteAccess.Start()
	remoteAccess.ListenGateway(getRemoteGatewayPort())
	defer remoteAccess.Stop()
	remoteAccessHandler := handlers.NewRemoteAccessHandler(remoteAccess)
	pushHandler := handlers.NewPushHandler(db, remoteAccess)

	r := mux.NewRouter()

	r.Use(recoverMiddleware)
	r.Use(bodyLimitMiddleware)
	r.Use(loggingMiddleware)

	// Public routes (no authentication required)
	r.HandleFunc("/api/auth/login", authHandler.Login).Methods("POST")
	r.HandleFunc("/api/health", healthCheck).Methods("GET")


	// Webhook routes for receiving data from devices (NO AUTHENTICATION)
	r.HandleFunc("/webhook/meter", webhookHandler.ReceiveMeterReading).Methods("GET", "POST")
	r.HandleFunc("/webhook/charger", webhookHandler.ReceiveChargerData).Methods("GET", "POST")
	r.HandleFunc("/webhook/charger-release", webhookHandler.ChargerRelease).Methods("GET", "POST")
	// Same endpoint under /api/ so it is reachable through nginx (which only proxies /api/).
	// Registered on the root router before the protected /api subrouter: key-protected, no JWT.
	r.HandleFunc("/api/webhook/charger-release", webhookHandler.ChargerRelease).Methods("GET", "POST")

	// Tenant portal: tenants sign in on mein-zev.ch and get a tenant JWT from the
	// remote gateway. Registered BEFORE the /api admin subrouter so portal
	// requests are not caught by the admin AuthMiddleware (which rejects tenant tokens).
	portal := r.PathPrefix("/api/portal").Subrouter()
	portal.Use(middleware.PortalMiddleware(cfg.JWTSecret, portalHandler.SessionValid))
	portal.HandleFunc("/me", portalHandler.Me).Methods("GET")
	portal.HandleFunc("/invoices", portalHandler.Invoices).Methods("GET")
	portal.HandleFunc("/invoices/{id}/pdf", portalHandler.InvoicePDF).Methods("GET")
	portal.HandleFunc("/charging", portalHandler.Charging).Methods("GET")
	portal.HandleFunc("/summary", portalHandler.Summary).Methods("GET")
	portal.HandleFunc("/years", portalHandler.Years).Methods("GET")

	// Protected API routes (authentication required)
	api := r.PathPrefix("/api").Subrouter()
	api.Use(middleware.AuthMiddleware(cfg.JWTSecret, authHandler.SessionValid))
	api.Use(middleware.LicenseMiddleware(licenseService))

	// License status / activation (not gated by the license middleware itself)
	api.HandleFunc("/license", licenseHandler.GetStatus).Methods("GET")
	api.HandleFunc("/license/activate", licenseHandler.Activate).Methods("POST")
	api.HandleFunc("/license/deactivate", licenseHandler.Deactivate).Methods("POST")

	api.HandleFunc("/remote-access", remoteAccessHandler.Get).Methods("GET")
	api.HandleFunc("/remote-access", remoteAccessHandler.Update).Methods("PUT")
	api.HandleFunc("/remote-access", remoteAccessHandler.Unpair).Methods("DELETE")
	api.HandleFunc("/remote-access/pairing", remoteAccessHandler.StartPairing).Methods("POST")
	api.HandleFunc("/remote-access/pairing", remoteAccessHandler.CancelPairing).Methods("DELETE")
	api.HandleFunc("/push", pushHandler.Get).Methods("GET")
	api.HandleFunc("/push/subscribe", pushHandler.Subscribe).Methods("POST")
	api.HandleFunc("/push/unsubscribe", pushHandler.Unsubscribe).Methods("POST")
	api.HandleFunc("/push/test", pushHandler.Test).Methods("POST")
	api.HandleFunc("/push/meter-offline", pushHandler.SetMeterOffline).Methods("PUT")

	api.HandleFunc("/auth/change-password", authHandler.ChangePassword).Methods("POST")
	api.HandleFunc("/auth/refresh", authHandler.RefreshToken).Methods("POST")
	api.HandleFunc("/debug/status", debugStatusHandler).Methods("GET")
	api.HandleFunc("/debug/health-history", healthHistoryHandler).Methods("GET")
	api.HandleFunc("/system/reboot", rebootHandler).Methods("POST")

	// Backup and Update endpoints
	api.HandleFunc("/system/backup", createBackupHandler(cfg.DatabasePath)).Methods("POST")
	api.HandleFunc("/system/backup/download", downloadBackupHandler).Methods("GET")
	api.HandleFunc("/system/backup/restore", restoreBackupHandler(cfg.DatabasePath)).Methods("POST")
	api.HandleFunc("/system/backups", listBackupsHandler).Methods("GET")
	api.HandleFunc("/system/backup/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(backupScheduler.Status())
	}).Methods("GET")
	api.HandleFunc("/system/backup/run", func(w http.ResponseWriter, r *http.Request) {
		if err := backupScheduler.RunOnce(); err != nil {
			http.Error(w, "Backup failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(backupScheduler.Status())
	}).Methods("POST")
	api.HandleFunc("/system/version", versionHandler).Methods("GET")
	api.HandleFunc("/system/update/check", checkUpdateHandler).Methods("GET")
	api.HandleFunc("/system/update/apply", applyUpdateHandler).Methods("POST")
	api.HandleFunc("/system/update/status", updateStatusHandler).Methods("GET")

	// NEW: Factory Reset endpoint
	api.HandleFunc("/system/factory-reset", factoryResetHandler(cfg.DatabasePath)).Methods("POST")

	// Email Alert Settings routes
	api.HandleFunc("/settings/email-alerts", emailAlertHandler.GetSettings).Methods("GET")
	api.HandleFunc("/settings/email-alerts", emailAlertHandler.UpdateSettings).Methods("PUT")
	api.HandleFunc("/settings/email-alerts/test", emailAlertHandler.TestEmail).Methods("POST")
	api.HandleFunc("/settings/email-alerts/test-health", emailAlertHandler.TestHealthReport).Methods("POST")
	api.HandleFunc("/settings/email-alerts/portal-status", emailAlertHandler.PortalStatus).Methods("GET")

	// Settings › Verbindungen (media on/off, presets, MQTT broker + live view)
	api.HandleFunc("/connections", connectionsHandler.Overview).Methods("GET")
	api.HandleFunc("/connections/media", connectionsHandler.GetMedia).Methods("GET")
	api.HandleFunc("/connections/media", connectionsHandler.UpdateMedia).Methods("PUT")
	api.HandleFunc("/connections/profiles", connectionsHandler.ListProfiles).Methods("GET")
	api.HandleFunc("/connections/profiles", connectionsHandler.SaveProfile).Methods("POST")
	api.HandleFunc("/connections/profiles/{id}", connectionsHandler.SaveProfile).Methods("PUT")
	api.HandleFunc("/connections/profiles/{id}", connectionsHandler.DeleteProfile).Methods("DELETE")
	api.HandleFunc("/connections/mqtt/preview", connectionsHandler.MQTTFieldPreview).Methods("POST")
	api.HandleFunc("/connections/mqtt/broker", connectionsHandler.BrokerStatus).Methods("GET")
	api.HandleFunc("/connections/mqtt/broker", connectionsHandler.UpdateBroker).Methods("PUT")
	api.HandleFunc("/connections/mqtt/broker/users", connectionsHandler.SetBrokerUser).Methods("POST")
	api.HandleFunc("/connections/mqtt/broker/users/{name}", connectionsHandler.DeleteBrokerUser).Methods("DELETE")
	api.HandleFunc("/connections/mqtt/monitor/target", connectionsHandler.GetMonitorTarget).Methods("GET")
	api.HandleFunc("/connections/mqtt/monitor/target", connectionsHandler.SetMonitorTarget).Methods("PUT")
	api.HandleFunc("/connections/mqtt/monitor/start", connectionsHandler.StartMonitor).Methods("POST")
	api.HandleFunc("/connections/mqtt/monitor/stop", connectionsHandler.StopMonitor).Methods("POST")
	api.HandleFunc("/connections/mqtt/monitor", connectionsHandler.MonitorSnapshot).Methods("GET")

	// User routes
	api.HandleFunc("/users", userHandler.List).Methods("GET")
	api.HandleFunc("/users", userHandler.Create).Methods("POST")
	api.HandleFunc("/users/{id}", userHandler.Get).Methods("GET")
	api.HandleFunc("/users/{id}", userHandler.Update).Methods("PUT")
	api.HandleFunc("/users/{id}", userHandler.Delete).Methods("DELETE")
	api.HandleFunc("/users/admin-for-buildings", userHandler.GetAdminUsersForBuildings).Methods("GET")

	// Building routes
	api.HandleFunc("/buildings", buildingHandler.List).Methods("GET")
	api.HandleFunc("/buildings", buildingHandler.Create).Methods("POST")
	api.HandleFunc("/buildings/{id}", buildingHandler.Get).Methods("GET")
	api.HandleFunc("/buildings/{id}", buildingHandler.Update).Methods("PUT")
	api.HandleFunc("/buildings/{id}", buildingHandler.Delete).Methods("DELETE")

	// Meter routes
	api.HandleFunc("/meters/replace", meterHandler.ReplaceMeter).Methods("POST")
	api.HandleFunc("/meters/archived", meterHandler.GetArchivedMeters).Methods("GET")
	api.HandleFunc("/meters/test-smartme", meterHandler.TestSmartMeConnection).Methods("POST")      // Smart-me connection test
	api.HandleFunc("/meters/discover-smartme", meterHandler.DiscoverSmartMeDevices).Methods("POST") // Smart-me device discovery
	api.HandleFunc("/meters/reorder", meterHandler.Reorder).Methods("POST")                         // Persist custom card order
	api.HandleFunc("/meters", meterHandler.List).Methods("GET")
	api.HandleFunc("/meters", meterHandler.Create).Methods("POST")
	api.HandleFunc("/meters/{id}/deletion-impact", meterHandler.GetDeletionImpact).Methods("GET")
	api.HandleFunc("/meters/{id}/replacement-history", meterHandler.GetReplacementHistory).Methods("GET")
	api.HandleFunc("/meters/{id}/replacement-chain", meterHandler.GetReplacementChain).Methods("GET")
	api.HandleFunc("/meters/{id}/tariff-breakdown", meterHandler.GetTariffBreakdown).Methods("GET")
	api.HandleFunc("/meters/{id}/archive", meterHandler.Archive).Methods("POST")
	api.HandleFunc("/meters/{id}/unarchive", meterHandler.Unarchive).Methods("POST")
	api.HandleFunc("/meters/{id}", meterHandler.Get).Methods("GET")
	api.HandleFunc("/meters/{id}", meterHandler.Update).Methods("PUT")
	api.HandleFunc("/meters/{id}", meterHandler.Delete).Methods("DELETE")

	// Charger routes - IMPORTANT: Specific routes MUST come before {id} routes
	api.HandleFunc("/chargers/live-data", chargerHandler.GetLiveData).Methods("GET") // ✅ ADDED - Must be before {id}
	api.HandleFunc("/chargers/sessions/latest", chargerHandler.GetLatestSessions).Methods("GET")
	api.HandleFunc("/chargers/reorder", chargerHandler.Reorder).Methods("POST") // Persist custom card order
	api.HandleFunc("/chargers/{id}/deletion-impact", chargerHandler.GetDeletionImpact).Methods("GET")
	api.HandleFunc("/chargers/{id}/import-sessions", chargerHandler.ImportChargerSessionsFromCSV).Methods("POST")              // NEW: CSV Import
	api.HandleFunc("/chargers/{id}/import-e3dc-csv", chargerHandler.ImportE3DCSessionsCSV).Methods("POST")                     // E3/DC session export backfill
	api.HandleFunc("/chargers/{id}/sync-zaptec-history", chargerHandler.SyncZaptecHistory).Methods("POST")                     // NEW: Zaptec API range sync
	api.HandleFunc("/chargers/{id}/unassigned", chargerHandler.PreviewUnassigned).Methods("GET")                               // Charges without a card: preview
	api.HandleFunc("/chargers/{id}/unassigned/assign", chargerHandler.AssignUnassigned).Methods("POST")                       // ... assign to a card
	api.HandleFunc("/chargers/{id}/assign-batches", chargerHandler.ListAssignBatches).Methods("GET")                          // ... list assignments
	api.HandleFunc("/chargers/{id}/assign-batches/{batchId}/undo", chargerHandler.UndoAssignBatch).Methods("POST")            // ... undo one
	api.HandleFunc("/chargers/{id}/sessions", chargerHandler.GetChargerSessions).Methods("GET")                                // NEW: Get sessions
	api.HandleFunc("/chargers/{id}/sessions", chargerHandler.DeleteChargerSessions).Methods("DELETE")                          // NEW: Delete sessions
	api.HandleFunc("/chargers/{id}/e3dc-session-history", chargerHandler.GetE3DCSessionHistory).Methods("GET")                 // E3/DC per-session history
	api.HandleFunc("/chargers/{id}/e3dc-backfill-rescan", chargerHandler.RescanE3DCBackfill).Methods("POST")                   // E3/DC rebuild backfill in range
	api.HandleFunc("/chargers/{id}/e3dc-session-history/{sessionId}/assign", chargerHandler.AssignE3DCSession).Methods("POST") // E3/DC manual RFID/user assignment
	api.HandleFunc("/chargers", chargerHandler.List).Methods("GET")
	api.HandleFunc("/chargers", chargerHandler.Create).Methods("POST")
	api.HandleFunc("/chargers/{id}", chargerHandler.Get).Methods("GET")
	api.HandleFunc("/chargers/{id}", chargerHandler.Update).Methods("PUT")
	api.HandleFunc("/chargers/{id}", chargerHandler.Delete).Methods("DELETE")

	// Controllable device routes - specific routes before {id}
	api.HandleFunc("/devices/status/live", deviceHandler.LiveStatus).Methods("GET")
	api.HandleFunc("/devices/discover", deviceHandler.Discover).Methods("POST")
	api.HandleFunc("/devices", deviceHandler.List).Methods("GET")
	api.HandleFunc("/devices", deviceHandler.Create).Methods("POST")
	api.HandleFunc("/devices/{id}/control", deviceHandler.Control).Methods("POST")
	api.HandleFunc("/devices/{id}/schedule", deviceHandler.UpdateSchedule).Methods("PUT")
	api.HandleFunc("/devices/{id}/guarantee", deviceHandler.UpdateGuarantee).Methods("PUT")
	api.HandleFunc("/devices/{id}/test", deviceHandler.Test).Methods("POST")
	api.HandleFunc("/devices/{id}/events", deviceHandler.Events).Methods("GET")
	api.HandleFunc("/devices/{id}", deviceHandler.Get).Methods("GET")
	api.HandleFunc("/devices/{id}", deviceHandler.Update).Methods("PUT")
	api.HandleFunc("/devices/{id}", deviceHandler.Delete).Methods("DELETE")

	// Billing routes
	api.HandleFunc("/billing/settings", billingHandler.GetSettings).Methods("GET")
	api.HandleFunc("/billing/settings", billingHandler.CreateSettings).Methods("POST")
	api.HandleFunc("/billing/settings", billingHandler.UpdateSettings).Methods("PUT")
	api.HandleFunc("/billing/settings/{id}", billingHandler.DeleteSettings).Methods("DELETE")
	api.HandleFunc("/billing/profiles", billingHandler.ListBillingProfiles).Methods("GET")
	api.HandleFunc("/billing/profiles", billingHandler.CreateBillingProfile).Methods("POST")
	api.HandleFunc("/billing/profiles/{id}", billingHandler.DeleteBillingProfile).Methods("DELETE")
	api.HandleFunc("/billing/generate", billingHandler.GenerateBills).Methods("POST")
	api.HandleFunc("/billing/check-data", billingHandler.CheckBillingData).Methods("POST")
	api.HandleFunc("/billing/invoices", billingHandler.ListInvoices).Methods("GET")
	api.HandleFunc("/billing/invoices/{id}", billingHandler.GetInvoice).Methods("GET")
	// Invoice PDFs need an admin token (were public with guessable ids).
	api.HandleFunc("/billing/invoices/{id}/pdf", billingHandler.DownloadPDF).Methods("GET")
	api.HandleFunc("/billing/invoices/{id}/payment", billingHandler.UpdateInvoicePayment).Methods("PUT")
	api.HandleFunc("/billing/invoices/{id}", billingHandler.DeleteInvoice).Methods("DELETE")
	api.HandleFunc("/billing/backup", billingHandler.BackupDatabase).Methods("GET")
	api.HandleFunc("/billing/debug/pdfs", billingHandler.DebugListPDFs).Methods("GET")

	// Auto Billing routes
	api.HandleFunc("/billing/auto-configs", autoBillingHandler.List).Methods("GET")
	api.HandleFunc("/billing/auto-configs", autoBillingHandler.Create).Methods("POST")
	api.HandleFunc("/billing/auto-configs/{id}", autoBillingHandler.Get).Methods("GET")
	api.HandleFunc("/billing/auto-configs/{id}", autoBillingHandler.Update).Methods("PUT")
	api.HandleFunc("/billing/auto-configs/{id}", autoBillingHandler.Delete).Methods("DELETE")
	api.HandleFunc("/billing/auto-configs/{id}/run-now", autoBillingHandler.RunNow).Methods("POST")

	// Bill layout customisation (per building) — main invoice page only.
	api.HandleFunc("/billing/layouts/{building_id}", billLayoutHandler.Get).Methods("GET")
	api.HandleFunc("/billing/layouts/{building_id}", billLayoutHandler.Upsert).Methods("PUT")
	api.HandleFunc("/billing/layouts/{building_id}/preview", billLayoutHandler.Preview).Methods("POST")

	// Shared Meters API
	api.HandleFunc("/shared-meters", sharedMeterHandler.List).Methods("GET")
	api.HandleFunc("/shared-meters", sharedMeterHandler.Create).Methods("POST")
	api.HandleFunc("/shared-meters/{id}", sharedMeterHandler.Get).Methods("GET")
	api.HandleFunc("/shared-meters/{id}", sharedMeterHandler.Update).Methods("PUT")
	api.HandleFunc("/shared-meters/{id}", sharedMeterHandler.Delete).Methods("DELETE")

	// Custom Line Items API
	api.HandleFunc("/custom-line-items", customItemHandler.List).Methods("GET")
	api.HandleFunc("/custom-line-items", customItemHandler.Create).Methods("POST")
	api.HandleFunc("/custom-line-items/{id}", customItemHandler.Get).Methods("GET")
	api.HandleFunc("/custom-line-items/{id}", customItemHandler.Update).Methods("PUT")
	api.HandleFunc("/custom-line-items/{id}", customItemHandler.Delete).Methods("DELETE")

	// Serve invoice PDFs from filesystem
	invoicesDir := "./invoices"
	if _, err := os.Stat("/home/pi/zev-billing/backend/invoices"); err == nil {
		invoicesDir = "/home/pi/zev-billing/backend/invoices"
	}
	// Ensure directory exists
	os.MkdirAll(invoicesDir, 0755)
	log.Printf("Serving invoice PDFs from: %s", invoicesDir)
	api.PathPrefix("/invoices/").Handler(http.StripPrefix("/api/invoices/", http.FileServer(http.Dir(invoicesDir))))

	// Dashboard routes
	api.HandleFunc("/dashboard/stats", dashboardHandler.GetStats).Methods("GET")
	api.HandleFunc("/dashboard/consumption", dashboardHandler.GetConsumption).Methods("GET")
	api.HandleFunc("/dashboard/consumption-by-building", dashboardHandler.GetConsumptionByBuilding).Methods("GET")
	api.HandleFunc("/dashboard/logs", dashboardHandler.GetLogs).Methods("GET")
	api.HandleFunc("/dashboard/self-consumption", dashboardHandler.GetSelfConsumption).Methods("GET")
	api.HandleFunc("/dashboard/system-health", dashboardHandler.GetSystemHealth).Methods("GET")
	api.HandleFunc("/dashboard/data-health", dashboardHandler.GetDataHealth).Methods("GET")
	api.HandleFunc("/dashboard/cost-overview", dashboardHandler.GetCostOverview).Methods("GET")
	api.HandleFunc("/dashboard/energy-flow", dashboardHandler.GetEnergyFlow).Methods("GET")
	api.HandleFunc("/dashboard/energy-flow-live", dashboardHandler.GetEnergyFlowLive).Methods("GET")
	api.HandleFunc("/dashboard/live-meters", dashboardHandler.GetLiveMeters).Methods("GET")
	api.HandleFunc("/dashboard/cost-preview", dashboardHandler.GetCostPreview).Methods("GET")
	api.HandleFunc("/dashboard/annual-report", dashboardHandler.GetAnnualReport).Methods("GET")
	api.HandleFunc("/dashboard/annual-report/pdf", dashboardHandler.GetAnnualReportPDF).Methods("GET")

	// Export route
	api.HandleFunc("/export/data", exportHandler.ExportData).Methods("GET")

	// Origins come from config (CORS_ALLOWED_ORIGINS env, default localhost dev
	// ports). No "*": with AllowCredentials it would let any site issue
	// authenticated requests. Production is same-origin behind nginx.
	c := cors.New(cors.Options{
		AllowedOrigins:   cfg.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		AllowCredentials: true,
		Debug:            false,
	})
	log.Printf("CORS allowed origins: %v", cfg.CORSAllowedOrigins)

	handler := c.Handler(r)

	server := &http.Server{
		Addr:         cfg.ServerAddress,
		Handler:      handler,
		ReadTimeout:  60 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  180 * time.Second,
	}

	// Setup graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	// Closed once the shutdown goroutine has finished, so main doesn't exit
	// (and close the database) while in-flight requests are still running.
	shutdownDone := make(chan struct{})

	go func() {
		defer close(shutdownDone)
		<-stop
		log.Println("Shutting down gracefully...")

		// Stop data collector (which will stop Loxone and Modbus collectors)
		if dataCollector != nil {
			dataCollector.Stop()
		}

		// Stop email alerter
		if emailAlerter != nil {
			emailAlerter.Stop()
		}

		// Stop device controller
		if deviceController != nil {
			deviceController.Stop()
		}

		// Stop backup scheduler
		if backupScheduler != nil {
			backupScheduler.Stop()
		}

		// Create a deadline for shutdown
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := server.Shutdown(ctx); err != nil {
			log.Printf("Server forced to shutdown: %v", err)
		}

		log.Println("Server stopped")
	}()

	log.Printf("Server starting on %s", cfg.ServerAddress)
	log.Println("Data collector running (15-minute intervals)")
	log.Println("  - HTTP Polling (primary)")
	log.Println("  - UDP Monitoring (backup)")
	log.Println("  - Loxone WebSocket (real-time)")
	log.Println("  - Modbus TCP (direct polling)")
	log.Println("Auto billing scheduler running (hourly checks)")
	log.Println("Webhook endpoints available:")
	log.Println("  - POST/GET /webhook/meter?meter_id=X")
	log.Println("  - POST/GET /webhook/charger?charger_id=X")
	log.Println("  - GET /webhook/charger-release?charger_id=X&key=K[&user=1|2|9]")
	log.Printf("Invoice PDFs will be served from: %s", invoicesDir)
	log.Println("Default credentials: admin / admin123")
	log.Println("IMPORTANT: Change default password after first login!")
	log.Println("===========================================")

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server failed to start: %v", err)
	}
	// ListenAndServe returns as soon as Shutdown starts; wait for it to finish.
	<-shutdownDone
}

func healthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
		"time":   time.Now().Format(time.RFC3339),
	})
}

func debugStatusHandler(w http.ResponseWriter, r *http.Request) {
	debugInfo := dataCollector.GetDebugInfo()

	// Add system health information
	systemHealth := services.GetSystemHealth()
	debugInfo["system_health"] = systemHealth

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(debugInfo)
}

func healthHistoryHandler(w http.ResponseWriter, r *http.Request) {
	history := services.GetHealthHistory()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(history)
}

func rebootHandler(w http.ResponseWriter, r *http.Request) {
	log.Println("System reboot requested")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "rebooting"})

	go func() {
		time.Sleep(1 * time.Second)

		// Gracefully stop data collector
		if dataCollector != nil {
			dataCollector.Stop()
		}

		log.Println("Executing service restart...")

		cmd := exec.Command("systemctl", "restart", "zev-billing.service")
		if err := cmd.Run(); err != nil {
			log.Printf("Failed to restart via systemctl: %v", err)
			os.Exit(0)
		}
	}()
}

// listBackupsHandler returns all backup files (manual + automatic) newest-first.
func listBackupsHandler(w http.ResponseWriter, r *http.Request) {
	dir := services.BackupDir()
	type backupFile struct {
		Name     string `json:"name"`
		Size     int64  `json:"size"`
		Modified string `json:"modified"`
		Auto     bool   `json:"auto"`
	}
	files := []backupFile{}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
				continue
			}
			info, ierr := e.Info()
			if ierr != nil {
				continue
			}
			files = append(files, backupFile{
				Name:     e.Name(),
				Size:     info.Size(),
				Modified: info.ModTime().Format(time.RFC3339),
				Auto:     strings.HasPrefix(e.Name(), "zev-billing-auto_"),
			})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Modified > files[j].Modified })
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(files)
}

// Backup handler
func createBackupHandler(dbPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Println("Database backup requested")

		// Try to use home directory, fall back to current directory
		backupDir := "./backups"
		if homeDir, err := os.UserHomeDir(); err == nil {
			backupDir = filepath.Join(homeDir, "zev-billing-backups")
		}

		if err := os.MkdirAll(backupDir, 0755); err != nil {
			log.Printf("Failed to create backup directory: %v", err)
			http.Error(w, "Failed to create backup directory", http.StatusInternalServerError)
			return
		}

		timestamp := time.Now().Format("2006-01-02_15-04-05")
		backupName := fmt.Sprintf("zev-billing-backup_%s.db", timestamp)
		backupPath := filepath.Join(backupDir, backupName)

		// Copy database file
		source, err := os.Open(dbPath)
		if err != nil {
			log.Printf("Failed to open database: %v", err)
			http.Error(w, "Failed to open database", http.StatusInternalServerError)
			return
		}
		defer source.Close()

		destination, err := os.Create(backupPath)
		if err != nil {
			log.Printf("Failed to create backup file: %v", err)
			http.Error(w, "Failed to create backup file", http.StatusInternalServerError)
			return
		}
		defer destination.Close()

		if _, err := io.Copy(destination, source); err != nil {
			log.Printf("Failed to copy database: %v", err)
			http.Error(w, "Failed to copy database", http.StatusInternalServerError)
			return
		}

		log.Printf("Backup created successfully: %s", backupName)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":      "success",
			"backup_name": backupName,
			"backup_path": backupPath,
		})
	}
}

// Download backup handler
func downloadBackupHandler(w http.ResponseWriter, r *http.Request) {
	backupName := r.URL.Query().Get("file")
	if backupName == "" {
		http.Error(w, "Backup file name required", http.StatusBadRequest)
		return
	}

	// Security: prevent path traversal
	backupName = filepath.Base(backupName)

	// Try to use home directory, fall back to current directory
	backupDir := "./backups"
	if homeDir, err := os.UserHomeDir(); err == nil {
		backupDir = filepath.Join(homeDir, "zev-billing-backups")
	}

	backupPath := filepath.Join(backupDir, backupName)

	// Check if file exists
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		http.Error(w, "Backup file not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", backupName))
	http.ServeFile(w, r, backupPath)
}

// Restore backup handler
func restoreBackupHandler(dbPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Println("Database restore requested")

		// Parse multipart form
		if err := r.ParseMultipartForm(100 << 20); err != nil { // 100 MB max
			log.Printf("Failed to parse form: %v", err)
			http.Error(w, "Failed to parse form", http.StatusBadRequest)
			return
		}

		file, handler, err := r.FormFile("backup")
		if err != nil {
			log.Printf("Failed to get file from form: %v", err)
			http.Error(w, "No backup file provided", http.StatusBadRequest)
			return
		}
		defer file.Close()

		log.Printf("Restoring from backup: %s", handler.Filename)

		// Create temporary file in same directory as database
		dbDir := filepath.Dir(dbPath)
		tempPath := filepath.Join(dbDir, "restore.tmp")
		tempFile, err := os.Create(tempPath)
		if err != nil {
			log.Printf("Failed to create temp file: %v", err)
			http.Error(w, "Failed to create temp file", http.StatusInternalServerError)
			return
		}
		defer tempFile.Close()

		// Copy uploaded file to temp location
		if _, err := io.Copy(tempFile, file); err != nil {
			log.Printf("Failed to copy backup file: %v", err)
			os.Remove(tempPath)
			http.Error(w, "Failed to copy backup file", http.StatusInternalServerError)
			return
		}

		// Create backup of current database before restore
		backupCurrent := dbPath + ".before-restore." + time.Now().Format("2006-01-02_15-04-05") + ".db"
		if err := copyFile(dbPath, backupCurrent); err != nil {
			log.Printf("Failed to backup current database: %v", err)
			os.Remove(tempPath)
			http.Error(w, "Failed to backup current database", http.StatusInternalServerError)
			return
		}

		// Replace current database with restored one
		if err := os.Rename(tempPath, dbPath); err != nil {
			log.Printf("Failed to replace database: %v", err)
			// Restore from backup
			copyFile(backupCurrent, dbPath)
			os.Remove(tempPath)
			http.Error(w, "Failed to replace database", http.StatusInternalServerError)
			return
		}

		log.Println("Database restored successfully, restarting service...")

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "success",
			"message": "Database restored, service restarting",
		})

		// Restart service after successful restore
		go func() {
			// Gracefully stop data collector
			if dataCollector != nil {
				dataCollector.Stop()
			}

			time.Sleep(1 * time.Second)
			cmd := exec.Command("systemctl", "restart", "zev-billing.service")
			if err := cmd.Run(); err != nil {
				log.Printf("Failed to restart service: %v", err)
			}
		}()
	}
}

// Check for updates handler
func checkUpdateHandler(w http.ResponseWriter, r *http.Request) {
	log.Println("Checking for updates...")

	repoPath := findRepoPath()

	// Fetch latest changes
	fetchCmd := exec.Command("git", "-C", repoPath, "fetch", "origin", "main")
	if output, err := fetchCmd.CombinedOutput(); err != nil {
		log.Printf("Failed to fetch updates: %v, output: %s", err, string(output))
		http.Error(w, fmt.Sprintf("Failed to fetch updates: %s", string(output)), http.StatusInternalServerError)
		return
	}

	current := versionAt(repoPath, "HEAD")
	remote := versionAt(repoPath, "origin/main")
	if current.Commit == "" || remote.Commit == "" {
		log.Printf("Failed to read commits (current=%q, remote=%q)", current.Commit, remote.Commit)
		http.Error(w, "Failed to read current or remote version", http.StatusInternalServerError)
		return
	}

	updatesAvailable := current.Commit != remote.Commit

	// Get commit log if updates available
	var commitLog string
	var changes []ChangeEntry
	if updatesAvailable {
		logCmd := exec.Command("git", "-C", repoPath, "log", "--oneline", "HEAD..origin/main")
		if logOutput, err := logCmd.Output(); err == nil {
			commitLog = string(logOutput)
		}
		changes = changesBetween(repoPath, "HEAD", "origin/main")
	}
	if changes == nil {
		changes = []ChangeEntry{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"updates_available": updatesAvailable,
		"current":           current,
		"remote":            remote,
		"changes":           changes,
		// Kept for older frontends.
		"current_commit": current.Commit,
		"remote_commit":  remote.Commit,
		"commit_log":     commitLog,
		"repo_path":      repoPath,
	})
}

// Apply update handler
func updateStatusHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(updateStatus.toJSON())
}

func applyUpdateHandler(w http.ResponseWriter, r *http.Request) {
	log.Println("Update requested...")

	// Check if already updating
	updateStatus.mu.RLock()
	currentPhase := updateStatus.Phase
	updateStatus.mu.RUnlock()
	if currentPhase == "updating" || currentPhase == "queued" || currentPhase == "waiting" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "already_running",
			"message": "An update is already in progress.",
		})
		return
	}

	// Check if we're in a collection window — if so, queue it
	if dataCollector != nil && (dataCollector.IsCollecting() || services.IsCollectionWindow()) {
		updateStatus.set("queued", "Update queued — waiting for data collection to finish...", 0)
	} else {
		updateStatus.set("updating", "Starting update...", 0)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(updateStatus.toJSON())

	go func() {
		// Wait for safe window if needed
		if dataCollector != nil && (dataCollector.IsCollecting() || services.IsCollectionWindow()) {
			updateStatus.set("waiting", "Waiting for data collection to complete...", 0)
			if !dataCollector.WaitForSafeUpdateWindow(func(msg string) {
				updateStatus.set("waiting", msg, 0)
			}) {
				updateStatus.setError("Timeout waiting for safe update window. Try again later.")
				return
			}
		}

		updateStatus.set("updating", "Stopping data collector...", 5)

		// Gracefully stop data collector before update
		if dataCollector != nil {
			log.Println("Stopping data collector before update...")
			dataCollector.Stop()
		}

		time.Sleep(1 * time.Second)

		repoPath := findRepoPath()

		// Try to detect home directory for log file
		logFile := "./zev-billing-update.log"
		if homeDir, err := os.UserHomeDir(); err == nil {
			logFile = filepath.Join(homeDir, "zev-billing-update.log")
		}

		log.Println("Starting update process...")
		log.Printf("Repository path: %s", repoPath)
		log.Printf("Log file: %s", logFile)

		// Create log file
		f, err := os.Create(logFile)
		if err != nil {
			log.Printf("Failed to create log file: %v", err)
			updateStatus.setError(fmt.Sprintf("Failed to create log file: %v", err))
			return
		}
		defer f.Close()

		writeLog := func(message string) {
			timestamp := time.Now().Format("2006-01-02 15:04:05")
			logMsg := fmt.Sprintf("[%s] %s\n", timestamp, message)
			log.Print(logMsg)
			f.WriteString(logMsg)
		}

		// Helper to run a command and capture stderr for error reporting
		runCmd := func(name string, dir string, env []string, args ...string) error {
			cmd := exec.Command(args[0], args[1:]...)
			if dir != "" {
				cmd.Dir = dir
			}
			if env != nil {
				cmd.Env = env
			}
			cmd.Stdout = f
			// Capture stderr separately for error messages
			var stderrBuf strings.Builder
			cmd.Stderr = io.MultiWriter(f, &stderrBuf)
			if err := cmd.Run(); err != nil {
				errDetail := stderrBuf.String()
				if len(errDetail) > 500 {
					errDetail = errDetail[len(errDetail)-500:]
				}
				return fmt.Errorf("%s failed: %v\n%s", name, err, strings.TrimSpace(errDetail))
			}
			return nil
		}

		writeLog(fmt.Sprintf("Repository path: %s", repoPath))

		// Stash local changes
		updateStatus.set("updating", "Stashing local changes...", 10)
		writeLog("Stashing local changes...")
		stashCmd := exec.Command("git", "-C", repoPath, "stash")
		stashCmd.Stdout = f
		stashCmd.Stderr = f
		stashCmd.Run() // Don't fail if nothing to stash

		// Pull latest changes
		updateStatus.set("updating", "Pulling latest changes from GitHub...", 20)
		writeLog("Pulling latest changes from GitHub...")
		if err := runCmd("Git pull", "", nil, "git", "-C", repoPath, "pull", "origin", "main"); err != nil {
			writeLog(err.Error())
			updateStatus.setError(err.Error())
			return
		}

		// Build backend
		updateStatus.set("updating", "Building backend...", 40)
		writeLog("Building backend...")
		backendPath := filepath.Join(repoPath, "backend")
		// The systemd service PATH usually lacks /usr/local/go/bin (where the
		// installer puts Go), so locate the go binary and prepend its directory
		// to PATH for the build subprocess (go itself shells out to the C
		// compiler, which needs a usable PATH too).
		goBin := "go"
		goDir := "/usr/local/go/bin"
		if p, err := exec.LookPath("go"); err == nil {
			goBin = p
			goDir = filepath.Dir(p)
		} else {
			for _, cand := range []string{"/usr/local/go/bin/go", "/usr/lib/go/bin/go", "/snap/bin/go"} {
				if _, statErr := os.Stat(cand); statErr == nil {
					goBin = cand
					goDir = filepath.Dir(cand)
					break
				}
			}
		}
		buildEnv := append(os.Environ(), "CGO_ENABLED=1")
		pathSet := false
		for i, e := range buildEnv {
			if strings.HasPrefix(e, "PATH=") {
				buildEnv[i] = "PATH=" + goDir + ":" + strings.TrimPrefix(e, "PATH=")
				pathSet = true
				break
			}
		}
		if !pathSet {
			buildEnv = append(buildEnv, "PATH="+goDir+":/usr/bin:/bin")
		}
		if err := runCmd("Backend build", backendPath, buildEnv, goBin, "build", "-o", "zev-billing"); err != nil {
			writeLog(err.Error())
			updateStatus.setError(err.Error())
			return
		}

		// Build frontend
		updateStatus.set("updating", "Installing frontend dependencies...", 60)
		writeLog("Installing frontend dependencies...")
		frontendPath := filepath.Join(repoPath, "frontend")
		if err := runCmd("npm install", frontendPath, nil, "npm", "install"); err != nil {
			writeLog(err.Error())
			updateStatus.setError(err.Error())
			return
		}

		updateStatus.set("updating", "Building frontend...", 75)
		writeLog("Building frontend...")
		if err := runCmd("Frontend build", frontendPath, nil, "npm", "run", "build"); err != nil {
			writeLog(err.Error())
			updateStatus.setError(err.Error())
			return
		}

		// Restart nginx
		updateStatus.set("updating", "Restarting nginx...", 90)
		ensureNginxCompression(repoPath, writeLog)
		writeLog("Restarting nginx...")
		nginxCmd := exec.Command("systemctl", "restart", "nginx")
		if err := nginxCmd.Run(); err != nil {
			writeLog(fmt.Sprintf("Warning: Failed to restart nginx: %v", err))
		}

		updateStatus.set("done", "Update completed! Restarting...", 100)
		writeLog("Update completed successfully!")
		writeLog("Exiting process - systemd will restart the service automatically...")

		// Exit the process - systemd will restart it automatically with the new binary
		time.Sleep(1 * time.Second)
		os.Exit(0)
	}()
}

// NEW: Factory Reset handler
func factoryResetHandler(dbPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Println("âš ï¸  FACTORY RESET REQUESTED âš ï¸ ")

		// Create a pre-reset backup first
		backupDir := "./backups"
		if homeDir, err := os.UserHomeDir(); err == nil {
			backupDir = filepath.Join(homeDir, "zev-billing-backups")
		}

		if err := os.MkdirAll(backupDir, 0755); err != nil {
			log.Printf("Failed to create backup directory: %v", err)
			http.Error(w, "Failed to create backup directory", http.StatusInternalServerError)
			return
		}

		// Create backup before reset
		timestamp := time.Now().Format("2006-01-02_15-04-05")
		backupName := fmt.Sprintf("zev-billing-before-factory-reset_%s.db", timestamp)
		backupPath := filepath.Join(backupDir, backupName)

		if err := copyFile(dbPath, backupPath); err != nil {
			log.Printf("Failed to create pre-reset backup: %v", err)
			http.Error(w, "Failed to create pre-reset backup", http.StatusInternalServerError)
			return
		}

		log.Printf("✅ Pre-reset backup created: %s", backupName)

		// Delete the current database
		if err := os.Remove(dbPath); err != nil {
			log.Printf("Failed to delete database: %v", err)
			http.Error(w, "Failed to delete database", http.StatusInternalServerError)
			return
		}

		log.Println("✅ Database deleted")

		// Delete all invoices
		invoicesDir := "./invoices"
		if _, err := os.Stat("/home/pi/zev-billing/backend/invoices"); err == nil {
			invoicesDir = "/home/pi/zev-billing/backend/invoices"
		}

		if err := os.RemoveAll(invoicesDir); err != nil {
			log.Printf("Warning: Failed to delete invoices directory: %v", err)
		} else {
			log.Println("✅ Invoices deleted")
		}

		// Recreate invoices directory
		os.MkdirAll(invoicesDir, 0755)

		log.Println("✅ Factory reset completed successfully")
		log.Println("âš ¡ Service will restart with fresh database...")

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":      "success",
			"message":     "Factory reset completed. Service restarting with fresh database.",
			"backup_name": backupName,
			"backup_path": backupPath,
		})

		// Restart service to initialize fresh database
		go func() {
			if dataCollector != nil {
				dataCollector.Stop()
			}

			time.Sleep(1 * time.Second)
			cmd := exec.Command("systemctl", "restart", "zev-billing.service")
			if err := cmd.Run(); err != nil {
				log.Printf("Failed to restart service: %v", err)
				// If systemctl fails, just exit - systemd will restart us
				os.Exit(0)
			}
		}()
	}
}

// Helper function to copy files
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	return err
}

// getRemoteGatewayPort is the localhost port the mein-zev.ch tunnel connects to.
func getRemoteGatewayPort() int {
	if v := os.Getenv("REMOTE_GATEWAY_PORT"); v != "" {
		var p int
		if _, err := fmt.Sscanf(v, "%d", &p); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return remoteproto.GatewayPort
}
