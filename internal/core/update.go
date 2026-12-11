package core

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Releases are read from, and only from, this repository.
const (
	releaseLatest   = "https://github.com/abxda/runexecai/releases/latest"
	releaseTagPage  = "https://github.com/abxda/runexecai/releases/tag/"
	releaseDownload = "https://github.com/abxda/runexecai/releases/download/"
)

// UpdateState is what the interface shows about a newer version.
type UpdateState struct {
	Checked   time.Time `json:"checked"`
	Reached   bool      `json:"reached"` // GitHub answered
	Available bool      `json:"available"`
	Version   string    `json:"version,omitempty"`
	Page      string    `json:"page,omitempty"`
	Stage     string    `json:"stage,omitempty"` // "", descargando, instalando, lista, error
	Percent   int       `json:"percent,omitempty"`
	Error     string    `json:"error,omitempty"`

	asset, sums string
}

// PlatformSuffix names this build's release package.
func PlatformSuffix() string {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	if arch == "" {
		arch = runtime.GOARCH
	}
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	return runtime.GOOS + "-" + arch + ext
}

// newerVersion compares dotted versions number by number.
func newerVersion(candidate, current string) bool {
	parse := func(v string) []int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			v = v[:i]
		}
		out := []int{}
		for _, part := range strings.Split(v, ".") {
			n, err := strconv.Atoi(part)
			if err != nil {
				return nil
			}
			out = append(out, n)
		}
		return out
	}
	a, b := parse(candidate), parse(current)
	if a == nil || b == nil {
		return false
	}
	for i := 0; i < len(a) || i < len(b); i++ {
		x, y := 0, 0
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// PackageName is the file a release publishes for this platform.
func PackageName(version string) string {
	return "RunExecAi-" + version + "-" + PlatformSuffix()
}

// latestTag asks GitHub which release is the latest. The answer is the address
// its "latest" page redirects to, which needs no account and has no hourly
// quota, unlike the API.
func latestTag(ctx context.Context) (string, error) {
	client := &http.Client{
		Timeout:       12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, releaseLatest, nil)
	req.Header.Set("User-Agent", "RunExecAi-updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	location := resp.Header.Get("Location")
	if !strings.HasPrefix(location, releaseTagPage) {
		return "", errors.New("no hay versiones publicadas")
	}
	tag := strings.TrimPrefix(location, releaseTagPage)
	for _, r := range tag {
		if !(r == '.' || r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return "", errors.New("etiqueta de versión inesperada")
		}
	}
	return tag, nil
}

// CheckUpdate asks GitHub for the latest release. It sends nothing about the
// person or their projects: it is a plain request for a public page.
func (a *App) CheckUpdate(ctx context.Context) UpdateState {
	state := UpdateState{Checked: time.Now()}
	if tag, err := latestTag(ctx); err == nil {
		state.Reached = true
		version := strings.TrimPrefix(tag, "v")
		if newerVersion(version, a.Version) {
			state.Available, state.Version, state.Page = true, version, releaseTagPage+tag
			state.asset = releaseDownload + tag + "/" + PackageName(version)
			state.sums = releaseDownload + tag + "/SHA256SUMS.txt"
		}
	}
	a.mu.Lock()
	if a.update.Stage == "" || a.update.Stage == "error" {
		a.update = state
	}
	out := a.update
	a.changedLocked()
	a.mu.Unlock()
	return out
}

func (a *App) setUpdate(fn func(*UpdateState)) {
	a.mu.Lock()
	fn(&a.update)
	a.changedLocked()
	a.mu.Unlock()
}

// InstallUpdate downloads the new version, checks it against the published
// checksum and puts it in place of this one. The settings (data), the portable
// tools (runtime) and every project stay as they are. On success the caller
// starts the new program and exits.
func (a *App) InstallUpdate(ctx context.Context) error {
	a.mu.Lock()
	state := a.update
	if a.running || a.busy != "" {
		a.mu.Unlock()
		return errors.New("espera a que termine el encargo en curso antes de actualizar")
	}
	if !state.Available || state.asset == "" {
		a.mu.Unlock()
		return errors.New("no hay una versión nueva que instalar")
	}
	if state.Stage == "descargando" || state.Stage == "instalando" {
		a.mu.Unlock()
		return errors.New("la actualización ya está en marcha")
	}
	a.update.Stage, a.update.Percent, a.update.Error = "descargando", 0, ""
	a.stopEngineLocked()
	a.saveLocked()
	a.changedLocked()
	a.mu.Unlock()

	fail := func(err error) error {
		a.setUpdate(func(u *UpdateState) { u.Stage, u.Error = "error", err.Error() })
		return err
	}
	work := filepath.Join(a.DataDir, "actualizacion")
	_ = os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return fail(err)
	}
	name := state.asset[strings.LastIndex(state.asset, "/")+1:]
	archive := filepath.Join(work, name)
	sum, err := download(ctx, state.asset, archive, func(percent int) {
		a.setUpdate(func(u *UpdateState) { u.Percent = percent })
	})
	if err != nil {
		return fail(fmt.Errorf("no se pudo descargar la actualización: %w", err))
	}
	sums, err := fetchText(ctx, state.sums)
	if err != nil {
		return fail(fmt.Errorf("no se pudo descargar la suma de verificación: %w", err))
	}
	expected := ""
	for _, line := range strings.Split(sums, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			expected = strings.ToLower(fields[0])
		}
	}
	if expected == "" || expected != sum {
		return fail(errors.New("la descarga no coincide con la suma publicada; no se instaló nada"))
	}

	a.setUpdate(func(u *UpdateState) { u.Stage = "instalando" })
	unpacked := filepath.Join(work, "nuevo")
	if strings.HasSuffix(name, ".zip") {
		err = unzip(archive, unpacked)
	} else {
		err = untar(archive, unpacked)
	}
	if err != nil {
		return fail(fmt.Errorf("no se pudo abrir el paquete: %w", err))
	}
	source := unpacked
	if entries, rerr := os.ReadDir(unpacked); rerr == nil && len(entries) == 1 && entries[0].IsDir() {
		source = filepath.Join(unpacked, entries[0].Name())
	}
	if _, err := os.Stat(filepath.Join(source, exe("runexecai"))); err != nil {
		return fail(errors.New("el paquete descargado no trae el programa"))
	}
	if err := replaceTree(source, a.AppDir); err != nil {
		return fail(fmt.Errorf("no se pudieron reemplazar los archivos: %w", err))
	}
	a.setUpdate(func(u *UpdateState) { u.Stage = "lista" })
	return nil
}

func download(ctx context.Context, url, dest string, progress func(int)) (string, error) {
	if !strings.HasPrefix(url, releaseDownload) {
		return "", errors.New("dirección de descarga no permitida")
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "RunExecAi-updater")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("código %d", resp.StatusCode)
	}
	out, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer out.Close()
	hasher := sha256.New()
	buffer := make([]byte, 256*1024)
	var done int64
	last := -1
	for {
		n, rerr := resp.Body.Read(buffer)
		if n > 0 {
			if _, werr := out.Write(buffer[:n]); werr != nil {
				return "", werr
			}
			hasher.Write(buffer[:n])
			done += int64(n)
			if resp.ContentLength > 0 {
				if percent := int(done * 100 / resp.ContentLength); percent != last {
					last = percent
					progress(percent)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func fetchText(ctx context.Context, url string) (string, error) {
	if !strings.HasPrefix(url, releaseDownload) {
		return "", errors.New("dirección de descarga no permitida")
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "RunExecAi-updater")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("código %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return string(raw), err
}

// safeJoin refuses archive entries that would land outside dest.
func safeJoin(dest, name string) (string, error) {
	full := filepath.Join(dest, filepath.FromSlash(name))
	if !within(dest, full) {
		return "", errors.New("el paquete trae una ruta no permitida: " + name)
	}
	return full, nil
}

func unzip(archive, dest string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, file := range reader.File {
		full, err := safeJoin(dest, file.Name)
		if err != nil {
			return err
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(full, 0o755); err != nil {
				return err
			}
			continue
		}
		if !file.Mode().IsRegular() {
			continue
		}
		in, err := file.Open()
		if err != nil {
			return err
		}
		err = writeStream(full, in, 0o755)
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untar(archive, dest string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	zipped, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	reader := tar.NewReader(zipped)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		full, err := safeJoin(dest, header.Name)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(full, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeStream(full, reader, os.FileMode(header.Mode)&0o777|0o600); err != nil {
				return err
			}
		}
	}
}

func writeStream(path string, in io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, io.LimitReader(in, 2<<30)); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

const oldSuffix = ".anterior"

// replaceTree copies the new files over the installed ones. A file in use
// cannot be overwritten on Windows but can be renamed, so each existing file is
// first moved aside; the next start removes those leftovers. The data and
// runtime folders are never touched.
func replaceTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(source, path)
		if rel == "." {
			return nil
		}
		top := strings.Split(filepath.ToSlash(rel), "/")[0]
		if top == "data" || top == "runtime" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		dest := filepath.Join(target, rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		if _, serr := os.Stat(dest); serr == nil {
			_ = os.Remove(dest + oldSuffix)
			if rerr := os.Rename(dest, dest+oldSuffix); rerr != nil {
				return rerr
			}
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		in, oerr := os.Open(path)
		if oerr != nil {
			return oerr
		}
		defer in.Close()
		return writeStream(dest, in, info.Mode().Perm()|0o600)
	})
}

// CleanupOldFiles removes what a previous update moved aside.
func CleanupOldFiles(appDir string) {
	_ = filepath.WalkDir(appDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if name := d.Name(); path != appDir && (name == "data" || name == "runtime") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, oldSuffix) {
			_ = os.Remove(path)
		}
		return nil
	})
}
