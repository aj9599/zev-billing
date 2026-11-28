package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
)

// nginxGzipConf turns on compression for the app's JavaScript, CSS and API
// answers. Debian's nginx.conf already has "gzip on;" but compresses only
// HTML, so the browser downloaded the scripts uncompressed (about 3x more).
// Only directives that are commented out in the default nginx.conf are set
// here, so they don't clash; ensureNginxCompression checks that anyway.
const nginxGzipPath = "/etc/nginx/conf.d/zev-billing-gzip.conf"

const nginxGzipConf = `# Written by ZEV Billing (installer and in-app update). Safe to delete.
gzip_vary on;
gzip_proxied any;
gzip_comp_level 5;
gzip_min_length 1024;
gzip_types text/plain text/css text/javascript application/javascript application/json application/manifest+json image/svg+xml;
`

// ensureNginxCompression writes the gzip snippet if it is missing or
// outdated. If nginx rejects the configuration with it (for example because
// the same directive is already set elsewhere), the snippet is removed again
// so the web server keeps working.
func ensureNginxCompression(logf func(string)) {
	if _, err := os.Stat("/etc/nginx/conf.d"); err != nil {
		return
	}
	if old, err := os.ReadFile(nginxGzipPath); err == nil && bytes.Equal(old, []byte(nginxGzipConf)) {
		return
	}
	if err := os.WriteFile(nginxGzipPath, []byte(nginxGzipConf), 0o644); err != nil {
		logf(fmt.Sprintf("Note: could not enable nginx compression: %v", err))
		return
	}
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		os.Remove(nginxGzipPath)
		logf(fmt.Sprintf("Note: nginx compression not enabled, config test failed: %s", bytes.TrimSpace(out)))
		return
	}
	logf("Enabled nginx compression for scripts, styles and API responses")
}
