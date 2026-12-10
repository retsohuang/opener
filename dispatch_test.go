package main

import (
	"errors"
	"strings"
	"testing"
)

const chromeBinaryFixture = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

func stubOpenURL(t *testing.T) *string {
	t.Helper()
	var calledWith string
	orig := openURL
	openURL = func(line string) (string, error) { calledWith = line; return "", nil }
	t.Cleanup(func() { openURL = orig })
	return &calledWith
}

func stubFindChromeBinary(t *testing.T, find func() string) {
	t.Helper()
	orig := findChromeBinary
	findChromeBinary = find
	t.Cleanup(func() { findChromeBinary = orig })
}

func stubLaunchChromeAtProfile(t *testing.T, launch func(bin, email, url string) error) {
	t.Helper()
	orig := launchChromeAtProfile
	launchChromeAtProfile = launch
	t.Cleanup(func() { launchChromeAtProfile = orig })
}

func TestOpenRequestURL_NoEmailFallsBackToOpenURL(t *testing.T) {
	openURLCalledWith := stubOpenURL(t)
	stubFindChromeBinary(t, func() string { t.Fatal("must not search for Chrome when no email was sent"); return "" })

	logs, err := openRequestURL(openRequest{URL: "https://example.com/x"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *openURLCalledWith != "https://example.com/x" {
		t.Errorf("openURL called with %q, want the request URL", *openURLCalledWith)
	}
	if logs != "" {
		t.Errorf("logs = %q, want none: no profile was asked for", logs)
	}
}

func TestOpenRequestURL_InvalidEmailFallsBackToOpenURLAndSaysSo(t *testing.T) {
	openURLCalledWith := stubOpenURL(t)
	stubFindChromeBinary(t, func() string { t.Fatal("must not search for Chrome when the email is not valid"); return "" })

	logs, err := openRequestURL(openRequest{URL: "https://example.com/x", ChromeProfileEmail: "--incognito"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *openURLCalledWith != "https://example.com/x" {
		t.Errorf("openURL called with %q, want the request URL", *openURLCalledWith)
	}
	if !strings.Contains(logs, "not a valid email") {
		t.Errorf("logs = %q, want the reason the profile was not used", logs)
	}
}

func TestOpenRequestURL_NoChromeBinaryFallsBackToOpenURLAndSaysSo(t *testing.T) {
	openURLCalledWith := stubOpenURL(t)
	stubFindChromeBinary(t, func() string { return "" })
	stubLaunchChromeAtProfile(t, func(bin, email, url string) error {
		t.Fatal("must not launch when no Chrome binary was found")
		return nil
	})

	logs, err := openRequestURL(openRequest{URL: "https://example.com/x", ChromeProfileEmail: "retso.huang@ikala.ai"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *openURLCalledWith != "https://example.com/x" {
		t.Errorf("openURL called with %q, want the request URL", *openURLCalledWith)
	}
	if !strings.Contains(logs, "Google Chrome was not found") {
		t.Errorf("logs = %q, want the reason the profile was not used", logs)
	}
}

func TestOpenRequestURL_FailedChromeLaunchFallsBackToOpenURLAndSaysSo(t *testing.T) {
	openURLCalledWith := stubOpenURL(t)
	stubFindChromeBinary(t, func() string { return chromeBinaryFixture })
	stubLaunchChromeAtProfile(t, func(bin, email, url string) error { return errors.New("exec format error") })

	logs, err := openRequestURL(openRequest{URL: "https://example.com/x", ChromeProfileEmail: "retso.huang@ikala.ai"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *openURLCalledWith != "https://example.com/x" {
		t.Errorf("openURL called with %q, want the request URL", *openURLCalledWith)
	}
	if !strings.Contains(logs, "exec format error") {
		t.Errorf("logs = %q, want the launch error", logs)
	}
}

func TestOpenRequestURL_ValidEmailLaunchesChromeDirectlyWithNoOpenURLFallback(t *testing.T) {
	openURLCalledWith := stubOpenURL(t)
	stubFindChromeBinary(t, func() string { return chromeBinaryFixture })

	var gotBin, gotEmail, gotURL string
	stubLaunchChromeAtProfile(t, func(bin, email, url string) error {
		gotBin, gotEmail, gotURL = bin, email, url
		return nil
	})

	logs, err := openRequestURL(openRequest{URL: "https://example.com/x", ChromeProfileEmail: "retso.huang@ikala.ai"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *openURLCalledWith != "" {
		t.Error("openURL fallback must not fire when the direct Chrome launch succeeds")
	}
	if gotBin != chromeBinaryFixture {
		t.Errorf("binary = %q, want the found Chrome binary", gotBin)
	}
	if gotEmail != "retso.huang@ikala.ai" {
		t.Errorf("email = %q, want the request's email", gotEmail)
	}
	if gotURL != "https://example.com/x" {
		t.Errorf("url = %q, want the request URL", gotURL)
	}
	if logs != "" {
		t.Errorf("logs = %q, want none on a successful launch", logs)
	}
}
