// SPDX-License-Identifier: Apache-2.0

//go:build windows

// Package browser opens web pages and local pages in the default browser
// (the app registered for https links, not whatever opens .html files).
package browser

import (
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"snippingtoolenhanced/internal/output"
	"snippingtoolenhanced/internal/win"
)

// OpenFile opens a local page.
func OpenFile(path string) error { return launch(fileURL(path)) }

// maxDirect is the longest address passed on the command line (Windows
// allows 32767 characters for the whole command).
const maxDirect = 8000

// Open opens a web address. Very long addresses (a lot of text to translate)
// go through a small local page that forwards to them.
func Open(u string) error {
	if len(u) <= maxDirect {
		return launch(u)
	}
	dir := filepath.Join(output.DataDir(), "Browser")
	output.Cleanup(dir, 10*time.Minute)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	p := filepath.Join(dir, fmt.Sprintf("open-%d.html", time.Now().UnixNano()))
	page := `<!DOCTYPE html><meta charset="utf-8"><meta name="referrer" content="no-referrer"><title>Opening…</title>` +
		`<script>location.replace(` + jsString(u) + `)</script><a href="` + html.EscapeString(u) + `">Continue</a>`
	if err := os.WriteFile(p, []byte(page), 0o600); err != nil {
		return err
	}
	return OpenFile(p)
}

// Cleanup deletes forwarding pages older than 10 minutes.
func Cleanup() { output.Cleanup(filepath.Join(output.DataDir(), "Browser"), 10*time.Minute) }

func launch(u string) error {
	cmd := win.AssocCommand("https")
	exe, _ := splitCommand(cmd)
	if exe != "" && strings.HasSuffix(strings.ToLower(exe), ".exe") {
		c := exec.Command(exe)
		c.SysProcAttr = &syscall.SysProcAttr{CmdLine: fillCommand(cmd, u)}
		if err := c.Start(); err == nil {
			go c.Wait()
			return nil
		}
	}
	return win.ShellOpen(u)
}
