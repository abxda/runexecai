package core

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		candidate, current string
		want               bool
	}{
		{"0.1.1", "0.1.0", true},
		{"0.2.0", "0.1.9", true},
		{"1.0.0", "0.9.9", true},
		{"0.10.0", "0.9.0", true},
		{"v0.1.1", "0.1.0", true},
		{"0.1.0", "0.1.0", false},
		{"0.1.0", "0.1.1", false},
		{"0.1", "0.1.0", false},
		{"basura", "0.1.0", false},
		{"0.1.1", "0.0.0-dev", true},
	}
	for _, c := range cases {
		if got := newerVersion(c.candidate, c.current); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v, se esperaba %v", c.candidate, c.current, got, c.want)
		}
	}
}

func TestUnzipRefusesPathsOutside(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "malo.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, _ := writer.Create("../fuera.txt")
	_, _ = entry.Write([]byte("no"))
	_ = writer.Close()
	_ = file.Close()
	dest := filepath.Join(dir, "destino")
	if err := unzip(archive, dest); err == nil {
		t.Fatal("un paquete con rutas hacia fuera debe rechazarse")
	}
	if _, err := os.Stat(filepath.Join(dir, "fuera.txt")); err == nil {
		t.Fatal("se escribió un archivo fuera del destino")
	}
}

func TestReplaceTreeKeepsDataAndRuntime(t *testing.T) {
	source, target := filepath.Join(t.TempDir(), "nuevo"), filepath.Join(t.TempDir(), "instalado")
	write := func(root, rel, text string) {
		full := filepath.Join(root, rel)
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(rel string) string {
		raw, _ := os.ReadFile(filepath.Join(target, rel))
		return string(raw)
	}
	write(target, "runexecai", "viejo")
	write(target, "engine/zero", "motor viejo")
	write(target, "data/runexecai.json", "mis ajustes")
	write(target, "runtime/python/python", "mi python")
	write(source, "runexecai", "nuevo")
	write(source, "engine/zero", "motor nuevo")
	write(source, "engine/extra", "otro")
	write(source, "data/runexecai.json", "ajustes ajenos")
	write(source, "runtime/python/python", "python ajeno")
	if err := replaceTree(source, target); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{
		"runexecai": "nuevo", "engine/zero": "motor nuevo", "engine/extra": "otro",
		"data/runexecai.json": "mis ajustes", "runtime/python/python": "mi python",
		"runexecai" + oldSuffix: "viejo",
	} {
		if got := read(rel); got != want {
			t.Errorf("%s = %q, se esperaba %q", rel, got, want)
		}
	}
	CleanupOldFiles(target)
	if _, err := os.Stat(filepath.Join(target, "runexecai"+oldSuffix)); err == nil {
		t.Error("la copia anterior debía borrarse al limpiar")
	}
	if read("data/runexecai.json") != "mis ajustes" {
		t.Error("limpiar no debe tocar los datos")
	}
}

func TestPackageName(t *testing.T) {
	name := PackageName("0.1.0")
	if filepath.Ext(name) != ".zip" && filepath.Ext(name) != ".gz" {
		t.Errorf("nombre de paquete inesperado: %s", name)
	}
}
