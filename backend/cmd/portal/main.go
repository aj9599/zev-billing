// Command portal runs the mein-zev.ch portal (see package portalsvc).
//
// Settings come from the environment (usually /etc/mein-zev-portal.env):
//
//	PORTAL_ADDR              listen address, default 127.0.0.1:8095
//	PORTAL_DB                database file, default ./mein-zev-portal.db
//	PORTAL_PUBLIC_URL        https://mein-zev.ch
//	PORTAL_BASE_DOMAIN       mein-zev.ch (device addresses: <name>.mein-zev.ch)
//	PORTAL_INSTALLER_EMAILS  comma separated e-mails that are always installers
//	FIREBASE_PROJECT_ID      Firebase project id
//	FIREBASE_API_KEY         Firebase web API key (public, used by the login page)
//	FIREBASE_AUTH_DOMAIN     default <project>.firebaseapp.com
//	CF_API_TOKEN             Cloudflare API token (Tunnel: Edit, DNS: Edit)
//	CF_ACCOUNT_ID            Cloudflare account id
//	CF_ZONE_ID               zone id of mein-zev.ch
//	PORTAL_DEV_LOGIN=1       local testing only: log in by typing an e-mail
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/aj9599/zev-billing/backend/portalsvc"
)

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func main() {
	cfg := portalsvc.Config{
		PublicURL:       env("PORTAL_PUBLIC_URL", "https://mein-zev.ch"),
		BaseDomain:      env("PORTAL_BASE_DOMAIN", "mein-zev.ch"),
		FirebaseProject: env("FIREBASE_PROJECT_ID", ""),
		FirebaseAPIKey:  env("FIREBASE_API_KEY", ""),
		DevLogin:        env("PORTAL_DEV_LOGIN", "") == "1",
	}
	cfg.FirebaseDomain = env("FIREBASE_AUTH_DOMAIN", cfg.FirebaseProject+".firebaseapp.com")
	for _, e := range strings.Split(env("PORTAL_INSTALLER_EMAILS", ""), ",") {
		if e = strings.TrimSpace(e); e != "" {
			cfg.InstallerEmails = append(cfg.InstallerEmails, e)
		}
	}

	var verifier portalsvc.TokenVerifier
	switch {
	case cfg.DevLogin:
		if strings.HasPrefix(cfg.PublicURL, "https://") {
			log.Fatal("PORTAL_DEV_LOGIN must not be used with a public https address")
		}
		log.Printf("WARNING: dev login is on, anyone can sign in by typing an e-mail")
		verifier = portalsvc.DevVerifier{}
	case cfg.FirebaseProject == "" || cfg.FirebaseAPIKey == "":
		log.Fatal("FIREBASE_PROJECT_ID and FIREBASE_API_KEY are required")
	default:
		verifier = portalsvc.NewFirebaseVerifier(cfg.FirebaseProject)
	}

	cf := portalsvc.NewCloudflare(env("CF_API_TOKEN", ""), env("CF_ACCOUNT_ID", ""), env("CF_ZONE_ID", ""))
	if !cf.Enabled() {
		log.Printf("WARNING: Cloudflare not configured, paired devices get no tunnel")
	}

	store, err := portalsvc.OpenStore(env("PORTAL_DB", "./mein-zev-portal.db"))
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer store.Close()

	srv := &http.Server{
		Addr:              env("PORTAL_ADDR", "127.0.0.1:8095"),
		Handler:           portalsvc.NewServer(cfg, store, verifier, cf).Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		log.Printf("mein-zev portal listening on %s (%s)", srv.Addr, cfg.PublicURL)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
