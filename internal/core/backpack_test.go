package core

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIncompleteBackpack(t *testing.T) {
	app := t.TempDir()
	dir := filepath.Join(app, "runtime")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, incompletePack), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if FindRuntimeDir(app, dir) != "" {
		t.Fatal("se activó una mochila incompleta")
	}
}

func TestVisualCPPBeforeMoving(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("solo Windows x64")
	}
	root := t.TempDir()
	t.Setenv("SystemRoot", root)
	app := &App{AppDir: t.TempDir()}
	archive := filepath.Join(root, "mochila.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	if _, err := w.Create("runtime/visual-cpp-x64.txt"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := app.InstallBackpack(archive); err == nil || !strings.Contains(err.Error(), "Visual C++") {
		t.Fatalf("se esperaba el aviso de Visual C++: %v", err)
	}
	if _, err := os.Stat(archive); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(app.AppDir); err != nil || len(files) != 0 {
		t.Fatalf("se modificó la carpeta antes de instalar Visual C++: %v %v", files, err)
	}
}

func TestBackpackLayout(t *testing.T) {
	for _, name := range []string{`runtime\python\test.txt`, "runtime/../runexecai.exe", `runtime\..\data\settings`, "otro/test"} {
		dir := t.TempDir()
		archive := filepath.Join(dir, "mochila.zip")
		f, err := os.Create(archive)
		if err != nil {
			t.Fatal(err)
		}
		w := zip.NewWriter(f)
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("ok")); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		err = extractBackpack(archive, filepath.Join(dir, "runtime"), func(string) {})
		if name == `runtime\python\test.txt` {
			got, readErr := os.ReadFile(filepath.Join(dir, "runtime", "python", "test.txt"))
			if err != nil || readErr != nil || string(got) != "ok" {
				t.Fatalf("no se extrajo la mochila: %v, %v", err, readErr)
			}
		} else if err == nil {
			t.Errorf("se aceptó %s", name)
		}
	}
}

// Run against a freshly installed copy, without the host's developer tools.
func TestWindowsBackpack(t *testing.T) {
	app := os.Getenv("RUNEXECAI_TEST_BACKPACK")
	if runtime.GOOS != "windows" || app == "" {
		t.Skip("requiere una copia de prueba con mochila")
	}
	t.Setenv("PATH", filepath.Join(os.Getenv("SystemRoot"), "System32"))
	t.Setenv("GOPROXY", "off")
	t.Setenv("PYTHONNOUSERSITE", "1")
	work := t.TempDir()
	inv := DetectInventory(app, "")
	for _, tool := range inv.Tools {
		if !tool.Ready || tool.Origin != "portable" || !within(app, tool.Path) {
			t.Fatalf("falta %s portable: %s", tool.Name, tool.Path)
		}
		t.Log(tool.Name, tool.Version, tool.Path)
	}
	for name, text := range map[string]string{
		"sum.py": "import numpy,pandas,scipy,openpyxl\nprint(pandas.Series([6,7]).prod())",
		"sum.R":  "stopifnot(requireNamespace('ggplot2'),requireNamespace('dplyr'));cat(prod(c(6,7)))",
		"sum.go": "package main\nimport \"fmt\"\nfunc main(){fmt.Println(6*7)}",
		"sum.c":  "#include <stdio.h>\nint main(void){printf(\"%d\\n\",6*7);return 0;}",
	} {
		if err := os.WriteFile(filepath.Join(work, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, command := range map[string]string{
		"pip":    `call pip check && echo 42`,
		"pytest": `call pytest --version && echo 42`,
		"Python": `python sum.py`,
		"R":      `Rscript --vanilla sum.R`,
		"Git":    `git init -q && git add sum.c && git ls-files --error-unmatch sum.c && echo 42`,
		"Go":     `go build -o sumgo.exe sum.go && sumgo.exe`,
		"GCC":    `gcc sum.c -o sumc.exe && sumc.exe`,
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("cmd.exe", "/d", "/c", command)
			cmd.Dir = work
			cmd.Env = AgentEnv(inv, work)
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.HasSuffix(strings.TrimSpace(string(out)), "42") {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}
