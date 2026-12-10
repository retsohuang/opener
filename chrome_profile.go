package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

// validProfileEmail reports whether email is safe to hand to Chrome as a
// --profile-email value: exactly one @ with text on both sides, and no
// whitespace or control characters. It checks shape only; whether a profile
// is signed in to that account is Chrome's question to answer.
func validProfileEmail(email string) bool {
	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || domain == "" || strings.Contains(domain, "@") {
		return false
	}
	for _, r := range email {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// findChromeBinary locates the Google Chrome executable: LaunchServices
// resolution (via Spotlight metadata, which is backed by the LaunchServices
// registration) for the com.google.Chrome bundle identifier first, falling
// back to the two conventional install locations. Returns "" when none is
// found — the caller's contract is to fall back to the default browser
// rather than fail.
var findChromeBinary = func() string {
	if mdfind, err := exec.LookPath("mdfind"); err == nil {
		out, err := exec.Command(mdfind, "kMDItemCFBundleIdentifier == 'com.google.Chrome'").Output()
		if err == nil {
			for _, bundle := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				if bundle == "" {
					continue
				}
				if candidate := filepath.Join(bundle, "Contents", "MacOS", "Google Chrome"); isExecutableFile(candidate) {
					return candidate
				}
			}
		}
	}
	for _, dir := range []string{"/Applications", filepath.Join(os.Getenv("HOME"), "Applications")} {
		if candidate := filepath.Join(dir, "Google Chrome.app", "Contents", "MacOS", "Google Chrome"); isExecutableFile(candidate) {
			return candidate
		}
	}
	return ""
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// chromeProfileArgs is the Chrome command line for opening url in the
// profile signed in to email. Chrome resolves the email itself, so this
// package never reads Chrome's own files: macOS refuses a background service
// access to Chrome's `Local State` unless it holds Full Disk Access. When no
// profile matches the email, Chrome ignores the switch and opens the URL in
// its last-used profile.
func chromeProfileArgs(email, url string) []string {
	return []string{"--profile-email=" + email, url}
}

// launchChromeAtProfile executes the Chrome binary directly — never through
// `open --args`, which silently no-ops against an already-running Chrome.
// email must already have passed validProfileEmail. Non-blocking: Chrome may
// already be running (in which case this process forwards the request and
// exits fast) or may not be (in which case it becomes a long-lived process
// this daemon must not wait on).
var launchChromeAtProfile = func(chromeBinary, email, url string) error {
	cmd := exec.Command(chromeBinary, chromeProfileArgs(email, url)...)
	return cmd.Start()
}
