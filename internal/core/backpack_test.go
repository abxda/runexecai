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

func writeTestZip(t *testing.T, archive string, entries [][3]string) {
	t.Helper()
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, e := range entries { // name, kind ("file" or "link"), content
		h := &zip.FileHeader{Name: e[0], Method: zip.Deflate}
		if e[1] == "link" {
			h.SetMode(os.ModeSymlink | 0o777)
		} else {
			h.SetMode(0o644)
		}
		entry, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(e[2])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// A Linux backpack needs its symbolic links, and none may lead outside it.
func TestBackpackLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		dir := t.TempDir()
		archive := filepath.Join(dir, "mochila.zip")
		writeTestZip(t, archive, [][3]string{{"runtime/lib/libx.so.1", "file", "x"}, {"runtime/lib/libx.so", "link", "libx.so.1"}})
		if err := extractBackpack(archive, filepath.Join(dir, "runtime"), func(string) {}); err == nil {
			t.Fatal("en Windows no se admiten enlaces en la mochila")
		}
		return
	}
	good := [][3]string{
		{"runtime/lib/libx.so.1", "file", "x"},
		{"runtime/lib/libx.so", "link", "libx.so.1"},
		{"runtime/bin/x", "link", "../lib/libx.so"},
		{"runtime/sysroot/lib64", "link", "usr/lib64"},
		{"runtime/sysroot/usr/lib64/crt1.o", "file", "o"},
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "mochila.zip")
	writeTestZip(t, archive, good)
	dest := filepath.Join(dir, "runtime")
	if err := extractBackpack(archive, dest, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "bin", "x")); err != nil || string(got) != "x" {
		t.Fatalf("el enlace no lleva a su archivo: %q %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "sysroot", "lib64", "crt1.o")); err != nil || string(got) != "o" {
		t.Fatalf("el enlace a carpeta no funciona: %q %v", got, err)
	}
	if info, err := os.Stat(filepath.Join(dest, "lib", "libx.so.1")); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("no se conservaron los permisos: %v %v", info, err)
	}

	outside := filepath.Join(t.TempDir(), "secreto")
	if err := os.WriteFile(outside, []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, entries := range map[string][][3]string{
		"absoluto":      {{"runtime/a", "link", outside}},
		"hacia fuera":   {{"runtime/a", "link", "../../" + filepath.Base(filepath.Dir(outside)) + "/secreto"}},
		"roto":          {{"runtime/a", "link", "no-existe"}},
		"sobre archivo": {{"runtime/a", "file", "x"}, {"runtime/a/b", "link", "x"}},
		// Each link looks harmless alone; together they climb out of the folder.
		"encadenado": {{"runtime/s1/s2/b", "link", "../.."}, {"runtime/s1/s2/a", "link", "b/../.."}},
		"en bucle":   {{"runtime/a", "link", "b"}, {"runtime/b", "link", "a"}},
	} {
		dir := t.TempDir()
		archive := filepath.Join(dir, "mochila.zip")
		writeTestZip(t, archive, entries)
		if err := extractBackpack(archive, filepath.Join(dir, "runtime"), func(string) {}); err == nil {
			t.Errorf("se aceptó un enlace %s", name)
		}
	}
}

func TestBackpackSystem(t *testing.T) {
	dir := t.TempDir()
	open := func(names ...string) []*zip.File {
		archive := filepath.Join(dir, strings.ReplaceAll(strings.Join(names, "+"), "/", "_")+".zip")
		entries := [][3]string{}
		for _, n := range names {
			entries = append(entries, [3]string{n, "file", "x"})
		}
		writeTestZip(t, archive, entries)
		z, err := zip.OpenReader(archive)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { z.Close() })
		return z.File
	}
	windows := open("runtime/python/python.exe")
	linux := open("runtime/python/bin/python3")
	other := open("runtime/otra/cosa.txt")
	for _, c := range []struct {
		files []*zip.File
		goos  string
		ok    bool
	}{
		{windows, "windows", true}, {linux, "linux", true},
		{windows, "linux", false}, {linux, "windows", false},
		{other, "windows", true}, {other, "linux", true},
	} {
		if err := checkBackpackSystem(c.files, c.goos); (err == nil) != c.ok {
			t.Errorf("%s con %s: %v", c.goos, c.files[0].Name, err)
		}
	}
}

// Run against an installed copy: every tool must come from the backpack and
// work with nothing else on the PATH but the system's basic commands.
func TestLinuxBackpack(t *testing.T) {
	app := os.Getenv("RUNEXECAI_TEST_BACKPACK")
	if runtime.GOOS != "linux" || app == "" {
		t.Skip("requiere una copia de prueba con mochila")
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	work := t.TempDir()
	t.Setenv("HOME", work)
	inv := DetectInventory(app, "")
	for _, tool := range inv.Tools {
		if !tool.Ready || tool.Origin != "portable" || !within(app, tool.Path) {
			t.Fatalf("falta %s portable: %s", tool.Name, tool.Path)
		}
		t.Log(tool.Name, tool.Version, tool.Path)
	}
	if len(inv.Python) < 50 || len(inv.R) < 100 {
		t.Fatalf("el inventario no encontró los paquetes: %d de Python, %d de R", len(inv.Python), len(inv.R))
	}
	for name, text := range map[string]string{
		"sum.py":  "import numpy,pandas,scipy,openpyxl\nprint(pandas.Series([6,7]).prod())",
		"sum.R":   "stopifnot(requireNamespace('ggplot2'),requireNamespace('dplyr'));cat(prod(c(6,7)))",
		"sum.go":  "package main\nimport \"fmt\"\nfunc main(){fmt.Println(6*7)}",
		"sum.c":   "#include <stdio.h>\nint main(void){printf(\"%d\\n\",6*7);return 0;}",
		"sum.cpp": "#include <iostream>\nint main(){std::cout<<6*7<<std::endl;}",
		"sum.f90": "program s\n  print '(I0)', 6*7\nend program s\n",
		"cgo.go":  "package main\n// int f(void){return 42;}\nimport \"C\"\nimport \"fmt\"\nfunc main(){fmt.Println(C.f())}",
	} {
		if err := os.WriteFile(filepath.Join(work, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, command := range map[string]string{
		"pip":     `pip check && echo 42`,
		"pytest":  `pytest --version && echo 42`,
		"Python":  `python sum.py`,
		"python3": `python3 sum.py`,
		"R":       `Rscript --vanilla sum.R`,
		"Git":     `git init -q && git add sum.c && git ls-files --error-unmatch sum.c && echo 42`,
		"Go":      `go build -o sumgo sum.go && ./sumgo`,
		"cgo":     `CGO_ENABLED=1 go build -o sumcgo cgo.go && ./sumcgo`,
		"GCC":     `gcc sum.c -o sumc && ./sumc`,
		"C++":     `g++ sum.cpp -o sumcpp && ./sumcpp`,
		"Fortran": `gfortran sum.f90 -o sumf && ./sumf`,
		"make":    `printf 'r:\n\t@echo 42\n' > Makefile && make -s r`,
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("/bin/sh", "-c", command)
			cmd.Dir = work
			cmd.Env = append(AgentEnv(inv, work), "GOCACHE="+filepath.Join(work, "gocache"))
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.HasSuffix(strings.TrimSpace(string(out)), "42") {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}
