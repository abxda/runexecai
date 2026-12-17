package core

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// metaDir is the folder RunExecAi keeps inside each project: the log, the
// sessions' memory and the restore points travel with the project.
const metaDir = ".runexecai"

const (
	maxBackupFile = 8 << 20 // files above this size are tracked but not copied
	maxScanFiles  = 20000
)

var skippedDirs = map[string]bool{
	metaDir: true, ".git": true, "node_modules": true, "__pycache__": true, ".venv": true, "venv": true,
	"renv": true, ".Rproj.user": true, ".ipynb_checkpoints": true, ".mypy_cache": true, ".pytest_cache": true,
}

// Step is one thing the agent did inside an encargo.
type Step struct {
	Execution  string `json:"ejecucion,omitempty"`
	Skill      string `json:"habilidad,omitempty"`
	Connection string `json:"conexion,omitempty"`
	Remote     bool   `json:"deRed,omitempty"`

	ID      string `json:"id"`
	Kind    string `json:"kind"` // leer, escribir, cambiar, ejecutar, permiso, otro
	Tool    string `json:"tool"`
	Path    string `json:"path,omitempty"`
	Cmd     string `json:"cmd,omitempty"`
	Title   string `json:"title,omitempty"`
	State   string `json:"state"` // curso, espera, hecho, fallo, rechazado
	How     string `json:"how,omitempty"`
	Preview string `json:"preview,omitempty"`
	Output  string `json:"output,omitempty"`
	// Escalated: the command asked to run outside the sandbox (fuera) or with
	// more access than it gives (mas).
	Escalated string     `json:"escalated,omitempty"`
	Started   time.Time  `json:"started"`
	Ended     *time.Time `json:"ended,omitempty"`
}

// Encargo is one request from the person and everything done for it.
type Encargo struct {
	N          int        `json:"n"`
	Text       string     `json:"text"`
	State      string     `json:"state"` // curso, espera, terminado, error, detenido, deshecho
	Started    time.Time  `json:"started"`
	Ended      *time.Time `json:"ended,omitempty"`
	Steps      []*Step    `json:"steps"`
	Result     string     `json:"result,omitempty"`
	Live       string     `json:"live,omitempty"`
	Error      string     `json:"error,omitempty"`
	Tokens     int        `json:"tokens"`
	Requests   int        `json:"requests"`
	ContextEnd int        `json:"contextEnd"`
	Created    []string   `json:"created"`
	Changed    []string   `json:"changed"`
	Deleted    []string   `json:"deleted"`
	Commands   int        `json:"commands"`
	Checkpoint string     `json:"checkpoint,omitempty"`
}

// Note is a line in the log that is not an encargo (a level change, a summary).
type Note struct {
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}

// Decision is one entry of the permission history.
type Decision struct {
	Time    time.Time `json:"time"`
	Encargo int       `json:"encargo"`
	What    string    `json:"what"`
	Answer  string    `json:"answer"`
	Kind    string    `json:"kind"` // tu, auto, regla, rechazo, nivel
	Detail  string    `json:"detail,omitempty"`
}

// FileMark says what the agent did to a file and in which encargo.
type FileMark struct {
	Mark    string `json:"mark"` // creo, cambio, leyo
	Encargo int    `json:"encargo"`
	Before  string `json:"before,omitempty"` // content hash before the change
}

// Session is one sitting of work on a project, saved as it goes.
type Session struct {
	ID             string              `json:"id"`
	Started        time.Time           `json:"started"`
	Ended          *time.Time          `json:"ended,omitempty"`
	Title          string              `json:"title"`
	Summary        string              `json:"summary"`
	Pending        []string            `json:"pending"`
	Encargos       []*Encargo          `json:"encargos"`
	Notes          []Note              `json:"notes"`
	Decisions      []Decision          `json:"decisions"`
	Files          map[string]FileMark `json:"files"`
	Sent           int                 `json:"sent"`
	Received       int                 `json:"received"`
	Requests       int                 `json:"requests"`
	ContextTokens  int                 `json:"contextTokens"`
	ResumedFrom    string              `json:"resumedFrom,omitempty"`
	CarriedSummary string              `json:"carriedSummary,omitempty"`
	// Provisional is true while Summary is only the list of encargos, because
	// the model has not written the real one yet.
	Provisional bool `json:"provisional,omitempty"`
}

// Total is everything the model read and wrote in the session.
func (s *Session) Total() int { return s.Sent + s.Received }

// Project is an open folder.
type Project struct {
	Root string
	Name string
}

// OpenProject checks the folder and prepares its .runexecai directory.
func OpenProject(path string) (*Project, error) {
	abs, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return nil, errors.New("esa carpeta no existe o no se puede leer")
	}
	if filepath.Dir(abs) == abs {
		return nil, errors.New("elige una carpeta, no la raíz de una unidad")
	}
	if home, herr := os.UserHomeDir(); herr == nil && filepath.Clean(home) == abs {
		return nil, errors.New("elige una carpeta para el proyecto, no tu carpeta personal completa")
	}
	p := &Project{Root: abs, Name: filepath.Base(abs)}
	for _, sub := range []string{"sesiones", "puntos", "objetos", "papelera"} {
		if err := os.MkdirAll(filepath.Join(abs, metaDir, sub), 0o755); err != nil {
			return nil, errors.New("no se puede escribir en esa carpeta")
		}
	}
	return p, nil
}

func (p *Project) meta(parts ...string) string {
	return filepath.Join(append([]string{p.Root, metaDir}, parts...)...)
}

// Resolve turns a path relative to the project into an absolute one, refusing
// anything that leaves the project, also through a link.
func (p *Project) Resolve(rel string) (string, error) {
	rel = filepath.FromSlash(strings.TrimSpace(rel))
	full := rel
	if !filepath.IsAbs(rel) {
		full = filepath.Join(p.Root, rel)
	}
	full = filepath.Clean(full)
	if !within(p.Root, full) {
		return "", errors.New("ese archivo está fuera del proyecto")
	}
	if real, err := filepath.EvalSymlinks(full); err == nil {
		root, rerr := filepath.EvalSymlinks(p.Root)
		if rerr == nil && !within(root, real) {
			return "", errors.New("ese archivo apunta fuera del proyecto")
		}
	}
	return full, nil
}

// Rel returns the path as shown to people: relative, with forward slashes.
func (p *Project) Rel(path string) string {
	full := path
	if !filepath.IsAbs(path) {
		full = filepath.Join(p.Root, filepath.FromSlash(path))
	}
	rel, err := filepath.Rel(p.Root, filepath.Clean(full))
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}

// ---- sessions ----

func (p *Project) sessionPath(id string) string { return p.meta("sesiones", id+".json") }

// SaveSession writes the session to the project.
func (p *Project) SaveSession(s *Session) error { return writeJSON(p.sessionPath(s.ID), s) }

// LoadSession reads one session.
func (p *Project) LoadSession(id string) (*Session, error) {
	if strings.ContainsAny(id, `/\.`) {
		return nil, errors.New("identificador de sesión no válido")
	}
	var s Session
	if err := readJSON(p.sessionPath(id), &s); err != nil {
		return nil, err
	}
	normalizeSession(&s)
	return &s, nil
}

func normalizeSession(s *Session) {
	if s.Files == nil {
		s.Files = map[string]FileMark{}
	}
	if s.Pending == nil {
		s.Pending = []string{}
	}
	if s.Notes == nil {
		s.Notes = []Note{}
	}
	if s.Decisions == nil {
		s.Decisions = []Decision{}
	}
	if s.Encargos == nil {
		s.Encargos = []*Encargo{}
	}
	for _, e := range s.Encargos {
		if e.Steps == nil {
			e.Steps = []*Step{}
		}
		if e.Created == nil {
			e.Created = []string{}
		}
		if e.Changed == nil {
			e.Changed = []string{}
		}
		if e.Deleted == nil {
			e.Deleted = []string{}
		}
	}
}

// ListSessions returns every saved session, newest first.
func (p *Project) ListSessions() []*Session {
	entries, err := os.ReadDir(p.meta("sesiones"))
	out := []*Session{}
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if s, err := p.LoadSession(strings.TrimSuffix(entry.Name(), ".json")); err == nil {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.After(out[j].Started) })
	return out
}

// NewSession starts an empty session.
func NewSession() *Session {
	now := time.Now()
	s := &Session{ID: now.Format("20060102-150405"), Started: now}
	normalizeSession(s)
	return s
}

// ---- restore points ----

// FileInfo is what a restore point remembers of one file.
type FileInfo struct {
	Size int64  `json:"s"`
	Mod  int64  `json:"m"`
	Hash string `json:"h,omitempty"`
}

// Manifest maps each file of the project (relative, forward slashes) to its
// state at one moment.
type Manifest map[string]FileInfo

// Scan walks the project. With store true it also keeps a copy of every file
// small enough, named by its content, so the moment can be restored later.
func (p *Project) Scan(prev Manifest, store bool) Manifest {
	out := Manifest{}
	count := 0
	_ = filepath.WalkDir(p.Root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != p.Root && skippedDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		count++
		if count > maxScanFiles {
			return filepath.SkipAll
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		rel := p.Rel(path)
		fi := FileInfo{Size: info.Size(), Mod: info.ModTime().UnixNano()}
		if old, ok := prev[rel]; ok && old.Size == fi.Size && old.Mod == fi.Mod && old.Hash != "" {
			fi.Hash = old.Hash
		} else if store && info.Size() <= maxBackupFile {
			if hash, herr := p.storeObject(path); herr == nil {
				fi.Hash = hash
			}
		}
		out[rel] = fi
		return nil
	})
	return out
}

func (p *Project) objectPath(hash string) string { return p.meta("objetos", hash[:2], hash) }

func (p *Project) storeObject(path string) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	hasher := sha256.New()
	tmp, err := os.CreateTemp(p.meta("objetos"), "tmp-*")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(io.MultiWriter(hasher, tmp), in)
	tmp.Close()
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	hash := hex.EncodeToString(hasher.Sum(nil))
	dest := p.objectPath(hash)
	if _, serr := os.Stat(dest); serr == nil {
		os.Remove(tmp.Name())
		return hash, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return hash, nil
}

// SaveCheckpoint stores a manifest under an id.
func (p *Project) SaveCheckpoint(id string, m Manifest) error {
	return writeJSON(p.meta("puntos", id+".json"), m)
}

// LoadCheckpoint reads a manifest.
func (p *Project) LoadCheckpoint(id string) (Manifest, error) {
	m := Manifest{}
	err := readJSON(p.meta("puntos", id+".json"), &m)
	return m, err
}

func differs(a, b FileInfo) bool {
	if a.Hash != "" && b.Hash != "" {
		return a.Hash != b.Hash
	}
	return a.Size != b.Size || a.Mod != b.Mod
}

// DiffManifests lists what appeared, changed and disappeared between two moments.
func DiffManifests(before, after Manifest) (created, changed, deleted []string) {
	created, changed, deleted = []string{}, []string{}, []string{}
	for path, now := range after {
		old, ok := before[path]
		switch {
		case !ok:
			created = append(created, path)
		case differs(old, now):
			changed = append(changed, path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			deleted = append(deleted, path)
		}
	}
	sort.Strings(created)
	sort.Strings(changed)
	sort.Strings(deleted)
	return
}

// UndoPlan says what going back to a restore point would do.
type UndoPlan struct {
	Remove        []string `json:"remove"`        // created since: moved to the bin
	Restore       []string `json:"restore"`       // changed or deleted since: put back
	Unrecoverable []string `json:"unrecoverable"` // too large to have a copy
}

// PlanUndo compares the project now with a restore point.
func (p *Project) PlanUndo(target Manifest) UndoPlan {
	plan := UndoPlan{Remove: []string{}, Restore: []string{}, Unrecoverable: []string{}}
	current := p.Scan(target, false)
	for path, now := range current {
		old, ok := target[path]
		switch {
		case !ok:
			plan.Remove = append(plan.Remove, path)
		case differs(old, now):
			if old.Hash != "" {
				plan.Restore = append(plan.Restore, path)
			} else {
				plan.Unrecoverable = append(plan.Unrecoverable, path)
			}
		}
	}
	for path, old := range target {
		if _, ok := current[path]; !ok {
			if old.Hash != "" {
				plan.Restore = append(plan.Restore, path)
			} else {
				plan.Unrecoverable = append(plan.Unrecoverable, path)
			}
		}
	}
	sort.Strings(plan.Remove)
	sort.Strings(plan.Restore)
	sort.Strings(plan.Unrecoverable)
	return plan
}

// ApplyUndo returns the project to a restore point. Nothing is destroyed:
// whatever it replaces or removes goes to .runexecai/papelera.
func (p *Project) ApplyUndo(target Manifest) (UndoPlan, error) {
	plan := p.PlanUndo(target)
	bin := p.meta("papelera", time.Now().Format("20060102-150405"))
	toBin := func(rel string) error {
		src := filepath.Join(p.Root, filepath.FromSlash(rel))
		if _, err := os.Stat(src); err != nil {
			return nil
		}
		dest := filepath.Join(bin, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return os.Rename(src, dest)
	}
	for _, rel := range plan.Remove {
		if err := toBin(rel); err != nil {
			return plan, fmt.Errorf("no se pudo retirar %s: %w", rel, err)
		}
	}
	for _, rel := range plan.Restore {
		if err := toBin(rel); err != nil {
			return plan, fmt.Errorf("no se pudo apartar %s: %w", rel, err)
		}
		dest := filepath.Join(p.Root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return plan, err
		}
		if err := copyFile(p.objectPath(target[rel].Hash), dest); err != nil {
			return plan, fmt.Errorf("no se pudo restaurar %s: %w", rel, err)
		}
	}
	return plan, nil
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// ---- file map ----

// TreeEntry is one row of the file map.
type TreeEntry struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	Depth int    `json:"depth"`
	Size  int64  `json:"size"`
	Mod   int64  `json:"mod"`
}

// Tree lists the project's folders and files, folders first, in a stable order.
func (p *Project) Tree() []TreeEntry {
	out := []TreeEntry{}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if len(out) > 3000 || depth > 8 {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].IsDir() != entries[j].IsDir() {
				return entries[i].IsDir()
			}
			return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
		})
		for _, entry := range entries {
			full := filepath.Join(dir, entry.Name())
			if entry.IsDir() {
				if skippedDirs[entry.Name()] {
					continue
				}
				out = append(out, TreeEntry{Path: p.Rel(full), Name: entry.Name(), Dir: true, Depth: depth})
				walk(full, depth+1)
				continue
			}
			info, ierr := entry.Info()
			if ierr != nil {
				continue
			}
			out = append(out, TreeEntry{Path: p.Rel(full), Name: entry.Name(), Depth: depth, Size: info.Size(), Mod: info.ModTime().Unix()})
		}
	}
	walk(p.Root, 0)
	return out
}

// ---- previews ----

// Preview is what the interface shows of a file without opening it.
type Preview struct {
	Path     string     `json:"path"`
	Kind     string     `json:"kind"` // texto, tabla, imagen, otro
	Size     int64      `json:"size"`
	Mod      int64      `json:"mod"`
	Text     string     `json:"text,omitempty"`
	Lines    int        `json:"lines,omitempty"`
	Rows     [][]string `json:"rows,omitempty"`
	RowCount int        `json:"rowCount,omitempty"`
	Columns  int        `json:"columns,omitempty"`
	Cut      bool       `json:"cut,omitempty"`
}

var imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml", ".bmp": "image/bmp"}

// ImageType returns the media type of an image file, or "".
func ImageType(path string) string { return imageTypes[strings.ToLower(filepath.Ext(path))] }

// PreviewFile reads the beginning of a file for display.
func (p *Project) PreviewFile(rel string) (Preview, error) {
	full, err := p.Resolve(rel)
	if err != nil {
		return Preview{}, err
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return Preview{}, errors.New("ese archivo ya no está")
	}
	out := Preview{Path: p.Rel(full), Size: info.Size(), Mod: info.ModTime().Unix(), Kind: "otro"}
	ext := strings.ToLower(filepath.Ext(full))
	if ImageType(full) != "" {
		out.Kind = "imagen"
		return out, nil
	}
	file, err := os.Open(full)
	if err != nil {
		return out, nil
	}
	defer file.Close()
	head := make([]byte, 96*1024)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	if !looksLikeText(head) {
		return out, nil
	}
	out.Cut = info.Size() > int64(n)
	text := string(head)
	if out.Cut {
		if i := strings.LastIndexByte(text, '\n'); i > 0 {
			text = text[:i]
		}
	}
	if ext == ".csv" || ext == ".tsv" {
		reader := csv.NewReader(strings.NewReader(text))
		reader.FieldsPerRecord = -1
		reader.LazyQuotes = true
		if ext == ".tsv" {
			reader.Comma = '\t'
		} else if strings.Count(strings.SplitN(text, "\n", 2)[0], ";") > strings.Count(strings.SplitN(text, "\n", 2)[0], ",") {
			reader.Comma = ';'
		}
		rows, rerr := reader.ReadAll()
		if rerr == nil && len(rows) > 0 {
			out.Kind = "tabla"
			out.Columns = len(rows[0])
			out.RowCount = len(rows) - 1
			if !out.Cut {
				out.Lines = len(rows)
			}
			limit := min(len(rows), 31)
			for _, row := range rows[:limit] {
				if len(row) > 12 {
					row = row[:12]
				}
				out.Rows = append(out.Rows, row)
			}
			return out, nil
		}
	}
	out.Kind = "texto"
	lines := strings.Split(text, "\n")
	out.Lines = len(lines)
	if len(lines) > 400 {
		lines = lines[:400]
		out.Cut = true
	}
	out.Text = strings.Join(lines, "\n")
	return out, nil
}

func looksLikeText(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	for _, b := range data[:min(len(data), 8000)] {
		if b == 0 {
			return false
		}
	}
	return utf8.Valid(trimPartialRune(data)) || isMostlyPrintable(data)
}

func trimPartialRune(data []byte) []byte {
	for i := 0; i < 4 && len(data) > 0; i++ {
		if utf8.Valid(data) {
			return data
		}
		data = data[:len(data)-1]
	}
	return data
}

func isMostlyPrintable(data []byte) bool {
	printable := 0
	for _, b := range data {
		if b >= 32 || b == '\n' || b == '\r' || b == '\t' {
			printable++
		}
	}
	return printable*100/len(data) > 95
}

// DiffLine is one line of "ver qué cambió".
type DiffLine struct {
	Op   string `json:"op"` // "+", "-" or " "
	Text string `json:"text"`
}

// DiffAgainst compares a file now with the copy kept under beforeHash. An
// empty hash means the file did not exist: everything is new.
func (p *Project) DiffAgainst(rel, beforeHash string) ([]DiffLine, error) {
	full, err := p.Resolve(rel)
	if err != nil {
		return nil, err
	}
	nowRaw, err := os.ReadFile(full)
	if err != nil {
		nowRaw = nil
	}
	var beforeRaw []byte
	if beforeHash != "" {
		beforeRaw, err = os.ReadFile(p.objectPath(beforeHash))
		if err != nil {
			return nil, errors.New("no hay copia de cómo estaba antes")
		}
	}
	if len(nowRaw) > 400*1024 || len(beforeRaw) > 400*1024 || !looksLikeText(nowRaw) || !looksLikeText(beforeRaw) {
		return nil, errors.New("el archivo no es texto o es demasiado grande para compararlo aquí")
	}
	a := splitLines(string(beforeRaw))
	b := splitLines(string(nowRaw))
	if len(a) > 3000 || len(b) > 3000 {
		return nil, errors.New("el archivo tiene demasiadas líneas para compararlo aquí")
	}
	return diffLines(a, b), nil
}

func splitLines(text string) []string {
	if text == "" {
		return []string{}
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// diffLines is a plain longest-common-subsequence diff; the inputs are capped
// by the caller, so the quadratic table stays small.
func diffLines(a, b []string) []DiffLine {
	n, m := len(a), len(b)
	table := make([][]int32, n+1)
	for i := range table {
		table[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else {
				table[i][j] = max(table[i+1][j], table[i][j+1])
			}
		}
	}
	out := []DiffLine{}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			out = append(out, DiffLine{" ", a[i]})
			i++
			j++
		case table[i+1][j] >= table[i][j+1]:
			out = append(out, DiffLine{"-", a[i]})
			i++
		default:
			out = append(out, DiffLine{"+", b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, DiffLine{"-", a[i]})
	}
	for ; j < m; j++ {
		out = append(out, DiffLine{"+", b[j]})
	}
	return out
}

var deliverableExt = map[string]string{
	".png": "Imagen", ".jpg": "Imagen", ".jpeg": "Imagen", ".gif": "Imagen", ".svg": "Imagen", ".webp": "Imagen",
	".pdf": "PDF", ".docx": "Word", ".doc": "Word", ".xlsx": "Excel", ".xls": "Excel", ".pptx": "PowerPoint",
	".csv": "Tabla", ".tsv": "Tabla", ".html": "Página", ".htm": "Página", ".md": "Documento", ".txt": "Texto",
	".json": "Datos", ".parquet": "Datos", ".rds": "Datos",
}

// DeliverableKind names the kind of result a file is, or "" when it is not one
// (code and scratch files are not what the person came for).
func DeliverableKind(path string) string {
	return deliverableExt[strings.ToLower(filepath.Ext(path))]
}
