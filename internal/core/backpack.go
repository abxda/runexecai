package core

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const incompletePack = ".mochila-incompleta"

// BackpackSupported reports whether a backpack exists for this system.
func BackpackSupported() bool {
	return (runtime.GOOS == "windows" || runtime.GOOS == "linux") && runtime.GOARCH == "amd64"
}

// A backpack is built for one system. Its Python tells which: python.exe at
// the top of the folder on Windows, bin/python3 on Linux.
func checkBackpackSystem(files []*zip.File, goos string) error {
	windows, linux := false, false
	for _, f := range files {
		switch f.Name {
		case "runtime/python/python.exe":
			windows = true
		case "runtime/python/bin/python3":
			linux = true
		}
	}
	switch {
	case goos == "linux" && windows && !linux:
		return errors.New("esta mochila es para Windows; en este equipo hace falta la de Linux x64")
	case goos == "windows" && linux && !windows:
		return errors.New("esta mochila es para Linux; en este equipo hace falta la de Windows x64")
	}
	return nil
}

// Check the selected archive before moving it. Older bundles are self-contained.
func NeedsVisualCPP(source string) (bool, error) {
	if !filepath.IsAbs(source) || !strings.EqualFold(filepath.Ext(source), ".zip") {
		return false, errors.New("elige el archivo ZIP de la mochila")
	}
	z, err := zip.OpenReader(source)
	if err != nil {
		return false, fmt.Errorf("no se puede leer la mochila ZIP: %w", err)
	}
	defer z.Close()
	if err := checkBackpackSystem(z.File, runtime.GOOS); err != nil {
		return false, err
	}
	for _, f := range z.File {
		if f.Name == "runtime/visual-cpp-x64.txt" {
			return !visualCPPReady(), nil
		}
	}
	return false, nil
}

// InstallBackpack publishes only a complete runtime. FindRuntimeDir discovers
// it relative to the executable even after moving the application to a USB.
func (a *App) InstallBackpack(source string) error {
	if !BackpackSupported() {
		return errors.New("la mochila requiere Windows o Linux de 64 bits (x64)")
	}
	a.mu.Lock()
	if a.running || a.busy != "" || a.inv.RuntimeDir != "" {
		a.mu.Unlock()
		return errors.New("termina el trabajo en curso y comprueba que no haya otra carpeta portable configurada")
	}
	a.busy = "Preparando la mochila"
	a.changedLocked()
	a.mu.Unlock()
	defer a.setBusy("")

	source = filepath.Clean(source)
	if !filepath.IsAbs(source) || !strings.EqualFold(filepath.Ext(source), ".zip") {
		return errors.New("elige el archivo ZIP de la mochila")
	}
	info, err := os.Lstat(source)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<30 {
		return errors.New("elige un ZIP local de hasta 4 GB, no un enlace")
	}
	if missing, err := NeedsVisualCPP(source); err != nil {
		return err
	} else if missing {
		return errors.New("instala Microsoft Visual C++ x64 y vuelve a comprobar")
	}
	dest := filepath.Join(a.AppDir, "runtime")
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return errors.New("ya existe runtime o no se puede acceder a esa ubicación; no se reemplazó nada")
	}
	archive := filepath.Join(a.AppDir, filepath.Base(source))
	local, err := os.Stat(archive)
	move := err != nil || !os.SameFile(info, local)
	installed := false
	if move {
		out, err := os.OpenFile(archive, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("no se puede guardar el ZIP junto al programa sin sobrescribir archivos: %w", err)
		}
		defer func() {
			if !installed {
				os.Remove(archive)
			}
		}()
		in, err := os.Open(source)
		if err != nil {
			out.Close()
			return err
		}
		n, err := io.Copy(out, io.LimitReader(in, info.Size()+1))
		in.Close()
		if err = errors.Join(err, out.Close()); err != nil {
			return fmt.Errorf("no se pudo copiar la mochila: %w", err)
		}
		if n != info.Size() {
			return errors.New("el tamaño del ZIP cambió mientras se copiaba")
		}
	}
	// Windows can hold individual files open for scanning, preventing a
	// directory rename. Publish by removing a marker, not moving the tree.
	if err := os.Mkdir(dest, 0o755); err != nil {
		return err
	}
	marker := filepath.Join(dest, incompletePack)
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		os.Remove(dest)
		return err
	}
	defer func() {
		if !installed {
			// Keep the marker if a file is still in use.
			entries, err := os.ReadDir(dest)
			if err != nil {
				return
			}
			for _, e := range entries {
				if e.Name() != incompletePack && os.RemoveAll(filepath.Join(dest, e.Name())) != nil {
					return
				}
			}
			os.Remove(marker)
			os.Remove(dest)
		}
	}()
	if err := extractBackpack(archive, dest, a.setBusy); err != nil {
		return err
	}
	a.setBusy("Comprobando las cinco herramientas")
	if _, err := os.Stat(filepath.Join(dest, "visual-cpp-x64.txt")); err == nil {
		if err := prepareVisualCPP(dest); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, filepath.Join(dest, "python", "python.exe"), "-I", "-B", "-c", "import numpy, pandas, pyarrow, sklearn, faiss, onnxruntime")
		hideWindow(cmd)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("no arrancaron las bibliotecas de Python. Actualiza Visual C++ x64 y vuelve a intentarlo: %w\n%s", err, output)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	inv := detectTools(dest)
	for _, t := range inv.Tools {
		if !t.Ready || t.Origin != "portable" || t.Version == "" {
			return fmt.Errorf("la mochila está incompleta o no funciona: %s", t.Name)
		}
	}
	if err := os.Remove(marker); err != nil {
		return fmt.Errorf("no se pudo activar la mochila: %w", err)
	}
	installed = true
	a.mu.Lock()
	a.inv = inv
	a.stopEngineLocked()
	md := []byte(inv.Markdown())
	err = os.WriteFile(filepath.Join(a.AppDir, "INVENTARIO.md"), md, 0o644)
	if a.project != nil {
		err = errors.Join(err, os.WriteFile(a.project.meta("INVENTARIO.md"), md, 0o644))
	}
	a.changedLocked()
	a.mu.Unlock()
	if err != nil {
		return fmt.Errorf("mochila instalada, pero no se pudo guardar el inventario: %w", err)
	}
	if move {
		current, err := os.Lstat(source)
		if err != nil || !os.SameFile(info, current) || current.Size() != info.Size() || !current.ModTime().Equal(info.ModTime()) {
			return errors.New("mochila instalada; el ZIP de origen cambió y no se retiró")
		}
		if err := os.Remove(source); err != nil {
			return fmt.Errorf("mochila instalada; también se conservó el ZIP original: %w", err)
		}
	}
	return nil
}

func extractBackpack(archive, dest string, progress func(string)) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("no se puede leer la mochila ZIP: %w", err)
	}
	defer z.Close()
	if len(z.File) == 0 || len(z.File) > 200000 {
		return errors.New("cantidad de archivos no válida para la mochila")
	}
	remaining := uint64(8 << 30)
	last := -1
	// Linux tools need their symbolic links (libfoo.so -> libfoo.so.1) and
	// their file modes. Windows backpacks carry neither and are extracted as
	// before.
	unix := runtime.GOOS != "windows"
	var links []*zip.File
	for i, f := range z.File {
		name := strings.TrimSuffix(strings.ReplaceAll(f.Name, `\`, "/"), "/")
		if name == "runtime" && f.Mode().IsDir() {
			continue
		}
		rel, ok := strings.CutPrefix(name, "runtime/")
		if !ok || !filepath.IsLocal(rel) || strings.Contains(rel, ":") || filepath.ToSlash(filepath.Clean(rel)) != rel ||
			strings.EqualFold(rel, incompletePack) ||
			(!f.Mode().IsRegular() && !f.Mode().IsDir() && !(unix && f.Mode()&os.ModeSymlink != 0)) {
			return fmt.Errorf("el ZIP debe contener únicamente la carpeta runtime; entrada no válida: %s", f.Name)
		}
		if f.UncompressedSize64 >= 2<<30 || f.UncompressedSize64 > remaining {
			return errors.New("la mochila supera el límite de extracción")
		}
		remaining -= f.UncompressedSize64
		full, err := safeJoin(dest, rel)
		if err != nil {
			return err
		}
		if pct := i * 100 / len(z.File); pct != last {
			progress(fmt.Sprintf("Extrayendo la mochila · %d %%", pct))
			last = pct
		}
		if f.Mode().IsDir() {
			if err := os.MkdirAll(full, 0o755); err != nil {
				return err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			links = append(links, f)
			continue
		}
		mode := os.FileMode(0o755)
		if unix {
			// Readable and replaceable by the owner, executable only if the
			// archive says so.
			mode = f.Mode().Perm()&0o755 | 0o600
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		err = writeStream(full, in, mode)
		in.Close()
		if err != nil {
			return fmt.Errorf("no se pudo extraer %s: %w", name, err)
		}
	}
	return extractLinks(links, dest)
}

// extractLinks creates the symbolic links after every file is in place, so no
// file is ever written through one, and then follows each to its end: it has
// to land on something inside the backpack.
func extractLinks(links []*zip.File, dest string) error {
	if len(links) == 0 {
		return nil
	}
	root, err := filepath.EvalSymlinks(dest)
	if err != nil {
		return err
	}
	made := make([]string, 0, len(links))
	for _, f := range links {
		name := strings.TrimSuffix(f.Name, "/")
		full, err := safeJoin(dest, strings.TrimPrefix(name, "runtime/"))
		if err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(io.LimitReader(in, 4097))
		in.Close()
		target := string(raw)
		if err != nil || target == "" || len(raw) > 4096 || filepath.IsAbs(target) || strings.ContainsAny(target, "\x00\\") {
			return fmt.Errorf("enlace no válido en la mochila: %s", name)
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.Symlink(target, full); err != nil {
			return fmt.Errorf("no se pudo crear el enlace %s: %w", name, err)
		}
		made = append(made, full)
	}
	for _, full := range made {
		end, err := filepath.EvalSymlinks(full)
		if err != nil || !within(root, end) {
			rel, _ := filepath.Rel(dest, full)
			return fmt.Errorf("la mochila trae un enlace que no lleva a ninguno de sus archivos: %s", filepath.ToSlash(rel))
		}
	}
	return nil
}
