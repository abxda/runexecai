//go:build windows

package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func visualCPPReady() bool {
	for _, dll := range []string{"msvcp140", "msvcp140_1", "msvcp140_atomic_wait", "vcomp140", "vcruntime140", "vcruntime140_1"} {
		if info, err := os.Stat(filepath.Join(os.Getenv("SystemRoot"), "System32", dll+".dll")); err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// These wheels import private, hashed names or require a specific local path.
// Create their local aliases only on the user's PC, never in the shared ZIP.
func prepareVisualCPP(dest string) error {
	for _, alias := range []struct{ folder, name, suffix string }{
		{`sklearn\.libs`, "vcomp140", ""},
		{`sklearn\.libs`, "msvcp140", ""},
		{"numpy.libs", "msvcp140", "a4c2229bdc2a2a630acdc095b4d86008"},
		{"pandas.libs", "msvcp140", "a4c2229bdc2a2a630acdc095b4d86008"},
		{"pyarrow.libs", "msvcp140", "d448dcabdad98c14abc6ff2741df95cd"},
		{"pyarrow.libs", "msvcp140_atomic_wait", "4bec1bd7c3f445519c6c93c879884a89"},
	} {
		dir := filepath.Join(dest, "python", "Lib", "site-packages", alias.folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", alias.name+".dll"))
		if err != nil {
			return fmt.Errorf("no se pudo leer Visual C++ x64: %w", err)
		}
		name := alias.name
		if alias.suffix != "" {
			name += "-" + alias.suffix
		}
		if err := os.WriteFile(filepath.Join(dir, name+".dll"), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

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
