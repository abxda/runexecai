//go:build windows

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// hideWindow keeps a console program from opening a window of its own. The
// process gets a console without a window, which its own children inherit.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// OpenPath opens a file or folder with the program Windows has for it.
func OpenPath(path string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
}

// RevealPath shows a file selected in the file explorer.
func RevealPath(path string) error {
	return exec.Command("explorer", "/select,"+path).Start()
}

// Roots lists the drives.
func Roots() []string {
	out := []string{}
	for letter := 'A'; letter <= 'Z'; letter++ {
		root := string(letter) + `:\`
		if _, err := os.Stat(root); err == nil {
			out = append(out, root)
		}
	}
	return out
}

// OpenBrowser opens the interface in its own window when Edge or Chrome is
// present, and in the default browser otherwise.
func OpenBrowser(url string) error {
	candidates := []string{}
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		if base == "" {
			continue
		}
		candidates = append(candidates,
			filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
	}
	for _, browser := range candidates {
		if _, err := os.Stat(browser); err == nil {
			if exec.Command(browser, "--app="+url, "--window-size=1440,900").Start() == nil {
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
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200}
	return cmd.Start()
}
