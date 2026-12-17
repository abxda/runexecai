//go:build !windows

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

func hideWindow(cmd *exec.Cmd) {}

func visualCPPReady() bool { return false }

func prepareVisualCPP(string) error { return os.ErrInvalid }

func opener() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

// OpenPath opens a file or folder with the program the system has for it.
func OpenPath(path string) error { return exec.Command(opener(), path).Start() }

// RevealPath shows a file in the file manager.
func RevealPath(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", "-R", path).Start()
	}
	return exec.Command(opener(), filepath.Dir(path)).Start()
}

// Roots lists where a folder search can start.
func Roots() []string {
	out := []string{}
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out, home)
	}
	return append(out, "/")
}

// OpenBrowser opens the interface in its own window when a Chromium browser is
// present, and in the default browser otherwise.
func OpenBrowser(url string) error {
	for _, browser := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge"} {
		if path, err := exec.LookPath(browser); err == nil {
			if exec.Command(path, "--app="+url, "--window-size=1440,900").Start() == nil {
				return nil
			}
		}
	}
	return OpenPath(url)
}

// DetachedStart starts a program that outlives this one.
func DetachedStart(path string, args ...string) error {
	cmd := exec.Command(path, args...)
	cmd.Dir = filepath.Dir(path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}
