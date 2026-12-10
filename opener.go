package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"

	"github.com/mitchellh/go-homedir"
	"github.com/pkg/browser"
	"github.com/spf13/cobra"
)

var version string
var commit string
var date string

type OpenerOptions struct {
	Network string `yaml:"network"`
	Address string `yaml:"address"`

	ErrOut io.Writer
}

func NewOpenerCmd(errOut io.Writer) *cobra.Command {
	var configPath string

	o := &OpenerOptions{
		Network: "unix",
		Address: "~/.opener.sock",
		ErrOut:  errOut,
	}

	cmd := &cobra.Command{
		Use: "opener",
		RunE: func(_ *cobra.Command, args []string) error {
			if err := LoadOpenerOptionsFromConfig(configPath, o); err != nil {
				return err
			}

			if err := o.Validate(); err != nil {
				return err
			}

			return o.Run()
		},
	}

	cmd.Flags().StringVar(&configPath, "config", configPath, "Path to the opener config file (defaults to ~/.config/opener/config.yaml)")

	cmd.AddCommand(newOpenCmd(errOut))

	return cmd
}

func (o *OpenerOptions) Validate() error {
	switch o.Network {
	case "unix":
		address, err := homedir.Expand(o.Address)
		if err != nil {
			return err
		}
		o.Address = address

		syscall.Umask(0077)

		if err := os.RemoveAll(o.Address); err != nil {
			return err
		}
	case "tcp":
	default:
		return errors.New("allowed network are: unix,tcp")
	}

	return nil
}

func (o *OpenerOptions) Run() error {
	fmt.Fprintf(o.ErrOut, "version: %s, commit: %s, date: %s\n", version, commit, date)
	fmt.Fprintf(o.ErrOut, "starting a server at %s\n", o.Address)

	ln, err := net.Listen(o.Network, o.Address)
	if err != nil {
		return err
	}

	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				fmt.Fprintln(o.ErrOut, err)
				return
			}

			go handleConnection(conn, o.ErrOut)
		}
	}()

	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	sig := <-c
	fmt.Fprintf(o.ErrOut, "got signal %s\n", sig)

	return nil
}

var browserMu sync.Mutex

// macOpenBinary is macOS's open(1), addressed by absolute path on purpose:
// a PATH lookup can resolve to a wrapper that routes URLs back into opener
// (the smart-open shim does exactly that), which turns this terminal open
// into an unbounded process cycle.
const macOpenBinary = "/usr/bin/open"

// runOpenCommand is the exec seam tests stub to assert what gets launched.
var runOpenCommand = func(name string, args ...string) (string, error) {
	var buf bytes.Buffer

	cmd := exec.Command(name, args...)
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	err := cmd.Run()

	return buf.String(), err
}

var openURL = func(line string) (string, error) {
	if runtime.GOOS == "darwin" {
		return runOpenCommand(macOpenBinary, line)
	}

	return browserOpenURL(line)
}

func browserOpenURL(line string) (string, error) {
	// We try out best avoiding race-condition on swapping browser.{Stdout,Stderr}.
	// This works in a case when there are two or more consumers exist for this package.
	//
	// Fingers-crossed when github.com/pkg/browser is used concurrently outside of this package...
	browserMu.Lock()

	stdout, stderr := browser.Stdout, browser.Stderr

	defer func() {
		browser.Stdout = stdout
		browser.Stderr = stderr

		browserMu.Unlock()
	}()

	var buf bytes.Buffer

	browser.Stdout = &buf
	browser.Stderr = &buf

	err := browser.OpenURL(line)

	return buf.String(), err
}

// openRequestURL launches Chrome directly at the profile signed in to the
// request's account email when the email is valid and Chrome can be found;
// otherwise it falls back to the inherited default-browser-aware openURL.
// The fallback never fails the open, and every fallback from a request that
// named an email says why in the returned logs.
func openRequestURL(req openRequest) (string, error) {
	if req.ChromeProfileEmail == "" {
		return openURL(req.URL)
	}

	reason := launchAtChromeProfile(req)
	if reason == "" {
		return "", nil
	}

	note := fmt.Sprintf("chrome profile %q not used: %s; opening with the default browser\n", req.ChromeProfileEmail, reason)
	logs, err := openURL(req.URL)
	return note + logs, err
}

// launchAtChromeProfile returns "" once Chrome was launched at the request's
// profile, or the reason it was not.
func launchAtChromeProfile(req openRequest) string {
	if !validProfileEmail(req.ChromeProfileEmail) {
		return "not a valid email"
	}
	chromeBinary := findChromeBinary()
	if chromeBinary == "" {
		return "Google Chrome was not found"
	}
	if err := launchChromeAtProfile(chromeBinary, req.ChromeProfileEmail, req.URL); err != nil {
		return err.Error()
	}
	return ""
}

func handleConnection(conn net.Conn, errOut io.Writer) {
	defer conn.Close()

	line, err := bufio.NewReader(conn).ReadString('\n')
	line = strings.TrimRight(line, "\n")
	fmt.Fprintf(errOut, "received %q\n", line)
	if err != nil {
		if err != io.EOF {
			fmt.Fprintln(errOut, err)
			return
		}
	}

	req := parseOpenRequest(line)

	// A status query asks about this host instead of asking for an open, so it
	// is answered on the same listener and never reaches the browser path.
	if req.isStatusQuery() {
		writeStatusResponse(conn, errOut)
		return
	}

	// Liveness probes (smart-open's health check, perch's opener-bridge
	// collector) connect and close without sending a URL. Opening the
	// resulting empty string would open a Finder window on this machine.
	if req.URL == "" {
		return
	}

	logs, err := openRequestURL(req)

	if logs != "" {
		fmt.Fprint(errOut, logs)
	}

	if err != nil {
		fmt.Fprintf(errOut, "failed to open %q: %v\n", req.URL, err)

		// Send back the logs from `open` to the client over e.g. the unix domain socket, so that
		// `open` on the client machine would work more like that on the server.
		//
		// Note that this works only when the client selected the protocol of SOCK_STREAM rather than e.g. SOCK_DGRAM.
		// `socat`, for example, negotiates the protocol to prefer SOCK_STREAM so you won't usually care.
		if _, err := conn.Write([]byte(logs)); err != nil {
			fmt.Fprintf(errOut, "failed to send error to client: %v\n", err)
		}
		return
	}
}
