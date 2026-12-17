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
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return errors.New("esta mochila requiere Windows de 64 bits (x64)")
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
	for i, f := range z.File {
		name := strings.TrimSuffix(strings.ReplaceAll(f.Name, `\`, "/"), "/")
		if name == "runtime" && f.Mode().IsDir() {
			continue
		}
		rel, ok := strings.CutPrefix(name, "runtime/")
		if !ok || !filepath.IsLocal(rel) || strings.Contains(rel, ":") || filepath.ToSlash(filepath.Clean(rel)) != rel ||
			strings.EqualFold(rel, incompletePack) ||
			(!f.Mode().IsRegular() && !f.Mode().IsDir()) {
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
		in, err := f.Open()
		if err != nil {
			return err
		}
		err = writeStream(full, in, 0o755)
		in.Close()
		if err != nil {
			return fmt.Errorf("no se pudo extraer %s: %w", name, err)
		}
	}
	return nil
}
