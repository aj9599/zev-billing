package main

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Version scheme
//
//   - The human version (e.g. "2.0.0") lives in the VERSION file at the repo
//     root. It is bumped by hand with each release: patch for fixes, minor for
//     new features, major for big or breaking changes.
//   - The build number is the number of commits on the checked-out branch
//     (git rev-list --count). It grows by one with every change merged to
//     main, so two installations with the same build run the same code.
//
// Both are read from the git checkout the service runs from, so no build
// flags are needed: the in-app updater and update.sh keep working unchanged.

// VersionInfo describes one version of the app (installed or available).
type VersionInfo struct {
	Version string `json:"version"`
	Build   int    `json:"build"`
	Commit  string `json:"commit"`
	Label   string `json:"label"`
}

var semverRe = regexp.MustCompile(`^\d+\.\d+\.\d+`)

func makeLabel(version string, build int) string {
	label := "Version " + version
	if build > 0 {
		label += " (Build " + strconv.Itoa(build) + ")"
	}
	return label
}

// findRepoPath locates the git checkout the service runs from.
func findRepoPath() string {
	repoPath := "/home/pi/zev-billing"
	if _, err := os.Stat(repoPath); os.IsNotExist(err) {
		if cwd, err := os.Getwd(); err == nil {
			if filepath.Base(cwd) == "backend" {
				repoPath = filepath.Dir(cwd)
			} else {
				repoPath = cwd
			}
			if _, err := os.Stat(filepath.Join(repoPath, ".git")); os.IsNotExist(err) {
				repoPath = filepath.Dir(repoPath)
			}
		}
	}
	return repoPath
}

// versionAt reads the version of a git revision ("HEAD", "origin/main", ...).
func versionAt(repoPath, rev string) VersionInfo {
	info := VersionInfo{Version: "0.0.0"}

	raw := ""
	if out, err := exec.Command("git", "-C", repoPath, "show", rev+":VERSION").Output(); err == nil {
		raw = string(out)
	} else if rev == "HEAD" {
		if b, err := os.ReadFile(filepath.Join(repoPath, "VERSION")); err == nil {
			raw = string(b)
		}
	}
	if v := semverRe.FindString(strings.TrimSpace(raw)); v != "" {
		info.Version = v
	}

	if out, err := exec.Command("git", "-C", repoPath, "rev-list", "--count", rev).Output(); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil {
			info.Build = n
		}
	}

	if out, err := exec.Command("git", "-C", repoPath, "rev-parse", "--short=7", rev).Output(); err == nil {
		info.Commit = strings.TrimSpace(string(out))
	}

	info.Label = makeLabel(info.Version, info.Build)
	return info
}

var (
	installedOnce    sync.Once
	installedVersion VersionInfo
)

// currentVersion returns the installed version. It is read once per process:
// after an update the service restarts, so the value is always fresh.
func currentVersion() VersionInfo {
	installedOnce.Do(func() {
		installedVersion = versionAt(findRepoPath(), "HEAD")
	})
	return installedVersion
}

func versionHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(currentVersion())
}

// ChangeEntry is one change between the installed and the available version.
type ChangeEntry struct {
	Title string `json:"title"`
	Date  string `json:"date"`
}

var prSuffixRe = regexp.MustCompile(`\s*\(#\d+\)\s*$`)

// changesBetween lists the commit subjects from..to, newest first, without
// the "(#12)" pull request suffix so the list reads like release notes.
func changesBetween(repoPath, from, to string) []ChangeEntry {
	out, err := exec.Command("git", "-C", repoPath, "log", "--no-merges",
		"--format=%ad%x09%s", "--date=short", from+".."+to).Output()
	if err != nil {
		return nil
	}
	var entries []ChangeEntry
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			continue
		}
		entries = append(entries, ChangeEntry{Date: parts[0], Title: prSuffixRe.ReplaceAllString(parts[1], "")})
	}
	return entries
}
