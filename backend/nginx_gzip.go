package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const nginxGzipPath = "/etc/nginx/conf.d/zev-billing-gzip.conf"

// ensureNginxCompression runs enable-compression.sh from the repository
// after an in-app update. The service normally runs as a regular user and
// cannot change the nginx config, so it only tries sudo without a password
// and otherwise logs the one-time command to run by hand.
func ensureNginxCompression(repoPath string, logf func(string)) {
	if _, err := os.Stat("/etc/nginx/conf.d"); err != nil {
		return
	}
	if _, err := os.Stat(nginxGzipPath); err == nil {
		return
	}
	script := filepath.Join(repoPath, "enable-compression.sh")
	if _, err := os.Stat(script); err != nil {
		return
	}
	var cmd *exec.Cmd
	if os.Geteuid() == 0 {
		cmd = exec.Command("bash", script)
	} else {
		cmd = exec.Command("sudo", "-n", "bash", script)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		logf(fmt.Sprintf("Note: nginx compression is not on yet. Run once on the Pi: sudo bash %s (%s)", script, bytes.TrimSpace(out)))
		return
	}
	logf("Enabled nginx compression for scripts, styles and API responses")
}
