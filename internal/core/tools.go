package core

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Tool is one of the programs the agent can use.
type Tool struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Command string `json:"command"`
	Version string `json:"version"`
	Path    string `json:"path"`
	Origin  string `json:"origin"` // "portable", "sistema" or "" when missing
	Ready   bool   `json:"ready"`
}

// Inventory is what this copy of RunExecAi brings with it.
type Inventory struct {
	RuntimeDir string    `json:"runtimeDir"`
	Tools      []Tool    `json:"tools"`
	PathDirs   []string  `json:"pathDirs"`
	Python     []string  `json:"pythonPackages"`
	R          []string  `json:"rPackages"`
	Checked    time.Time `json:"checked"`
}

// Ready counts the tools that answered.
func (inv Inventory) Ready() int {
	n := 0
	for _, t := range inv.Tools {
		if t.Ready {
			n++
		}
	}
	return n
}

type toolSpec struct {
	id, name, command string
	portable          []string // candidate paths under the runtime folder
	versionArgs       []string
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func toolSpecs() []toolSpec {
	return []toolSpec{
		{"python", "Python", "python", []string{"python/" + exe("python"), "python/bin/python3", "python/bin/python"}, []string{"--version"}},
		{"r", "R", "Rscript", []string{"R/bin/" + exe("Rscript"), "R/bin/x64/" + exe("Rscript")}, []string{"--version"}},
		{"go", "Go", "go", []string{"go/bin/" + exe("go")}, []string{"version"}},
		{"git", "Git", "git", []string{"git/cmd/" + exe("git"), "git/bin/" + exe("git")}, []string{"--version"}},
		{"gcc", "Compilador de C", "gcc", []string{"w64devkit/bin/" + exe("gcc"), "gcc/bin/" + exe("gcc")}, []string{"--version"}},
	}
}

var versionPattern = regexp.MustCompile(`\d+\.\d+(\.\d+)?`)

// FindRuntimeDir looks for the portable runtime: the configured folder first,
// then "runtime" next to the executable, then one level up.
func FindRuntimeDir(appDir, configured string) string {
	candidates := []string{}
	if strings.TrimSpace(configured) != "" {
		candidates = append(candidates, configured)
	}
	candidates = append(candidates, filepath.Join(appDir, "runtime"), filepath.Join(filepath.Dir(appDir), "runtime"))
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			if _, err := os.Lstat(filepath.Join(dir, incompletePack)); os.IsNotExist(err) {
				return dir
			}
		}
	}
	return ""
}

// DetectInventory finds each tool, in the portable runtime or else on the
// system, and asks it for its version.
func DetectInventory(appDir, configured string) Inventory {
	return detectTools(FindRuntimeDir(appDir, configured))
}

func detectTools(dir string) Inventory {
	inv := Inventory{RuntimeDir: dir, Checked: time.Now(), Python: []string{}, R: []string{}, PathDirs: []string{}}
	// Python's and Go's own Scripts/bin folders hold tools their packages add.
	extra := map[string][]string{"python": {"Scripts"}}
	for _, spec := range toolSpecs() {
		tool := Tool{ID: spec.id, Name: spec.name, Command: spec.command}
		if inv.RuntimeDir != "" {
			for _, rel := range spec.portable {
				full := filepath.Join(inv.RuntimeDir, filepath.FromSlash(rel))
				if info, err := os.Stat(full); err == nil && !info.IsDir() {
					tool.Path, tool.Origin = full, "portable"
					break
				}
			}
		}
		if tool.Path == "" {
			if found, err := exec.LookPath(spec.command); err == nil {
				tool.Path, tool.Origin = found, "sistema"
			} else if spec.id == "python" {
				if found, err := exec.LookPath("python3"); err == nil {
					tool.Path, tool.Origin, tool.Command = found, "sistema", "python3"
				}
			}
		}
		if tool.Path != "" {
			tool.Version, tool.Ready = toolVersion(tool.Path, spec.versionArgs)
			if tool.Origin == "portable" {
				dir := filepath.Dir(tool.Path)
				inv.PathDirs = append(inv.PathDirs, dir)
				for _, sub := range extra[spec.id] {
					if info, err := os.Stat(filepath.Join(dir, sub)); err == nil && info.IsDir() {
						inv.PathDirs = append(inv.PathDirs, filepath.Join(dir, sub))
					}
				}
			}
		}
		inv.Tools = append(inv.Tools, tool)
	}
	if inv.RuntimeDir != "" {
		inv.Python = listPythonPackages(filepath.Join(inv.RuntimeDir, "python"))
		inv.R = listDirs(filepath.Join(inv.RuntimeDir, "R", "library"))
		if len(inv.R) == 0 {
			// R keeps its library one level deeper on Linux.
			inv.R = listDirs(filepath.Join(inv.RuntimeDir, "R", "lib", "R", "library"))
		}
	}
	return inv
}

func toolVersion(path string, args []string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return "", false
	}
	first := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	if v := versionPattern.FindString(first); v != "" {
		return v, true
	}
	if v := versionPattern.FindString(string(out)); v != "" {
		return v, true
	}
	return "", err == nil
}

func listPythonPackages(pythonDir string) []string {
	seen := map[string]bool{}
	sites := []string{filepath.Join(pythonDir, "Lib", "site-packages"), filepath.Join(pythonDir, "lib", "site-packages")}
	// On Linux the folder carries the version: lib/python3.13/site-packages.
	if versioned, err := filepath.Glob(filepath.Join(pythonDir, "lib", "python3*", "site-packages")); err == nil {
		sites = append(sites, versioned...)
	}
	for _, site := range sites {
		entries, err := os.ReadDir(site)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".dist-info") {
				continue
			}
			name = strings.TrimSuffix(name, ".dist-info")
			if i := strings.LastIndex(name, "-"); i > 0 {
				name = name[:i] + " " + name[i+1:]
			}
			seen[name] = true
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

func listDirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	out := []string{}
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if entry.IsDir() {
			out = append(out, entry.Name())
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

// Markdown writes the inventory for people and for the agent. A copy goes into
// each project (.runexecai/INVENTARIO.md) so the agent can read it.
func (inv Inventory) Markdown() string {
	var b strings.Builder
	b.WriteString("# Inventario de herramientas\n\n")
	b.WriteString("Generado por RunExecAi el " + inv.Checked.Format("2006-01-02 15:04") + ". Se actualiza solo cada vez que se abre un proyecto.\n\n")
	if inv.RuntimeDir != "" {
		b.WriteString("Carpeta portable de herramientas: `" + inv.RuntimeDir + "`. Nada de esto está instalado en el equipo: vive en esa carpeta.\n\n")
	} else {
		b.WriteString("Esta copia no trae carpeta `runtime`; se usan las herramientas que el equipo ya tenga instaladas.\n\n")
	}
	b.WriteString("## Programas\n\n| Programa | Comando | Versión | De dónde | Estado |\n|---|---|---|---|---|\n")
	for _, t := range inv.Tools {
		state, origin, version := "no está", "—", "—"
		if t.Ready {
			state = "listo"
		} else if t.Path != "" {
			state = "no responde"
		}
		if t.Origin != "" {
			origin = t.Origin
		}
		if t.Version != "" {
			version = t.Version
		}
		b.WriteString(fmt.Sprintf("| %s | `%s` | %s | %s | %s |\n", t.Name, t.Command, version, origin, state))
	}
	b.WriteString("\nLos programas marcados como listos se llaman por su comando, sin ruta: ya están en el PATH del agente.\n")
	if len(inv.Python) > 0 {
		b.WriteString(fmt.Sprintf("\n## Paquetes de Python (%d)\n\n%s\n", len(inv.Python), strings.Join(inv.Python, ", ")))
	}
	if len(inv.R) > 0 {
		b.WriteString(fmt.Sprintf("\n## Paquetes de R (%d)\n\n%s\n", len(inv.R), strings.Join(inv.R, ", ")))
	}
	b.WriteString("\n## Reglas de uso\n\n- No hay internet: no se pueden descargar paquetes nuevos. Si falta uno, hay que resolverlo con lo que ya está.\n- No se usan instaladores del sistema ni permisos de administrador.\n")
	return b.String()
}

// Summary is the one-line version of the inventory for the agent's context.
func (inv Inventory) Summary() string {
	parts := []string{}
	for _, t := range inv.Tools {
		if t.Ready {
			parts = append(parts, strings.TrimSpace(t.Command+" "+t.Version))
		}
	}
	if len(parts) == 0 {
		return "ninguna detectada"
	}
	return strings.Join(parts, ", ")
}

// AgentEnv returns the environment for the engine: the portable tools first in
// PATH, the engine's own files inside dataDir, and lean mode on.
func AgentEnv(inv Inventory, dataDir string) []string {
	env := []string{}
	pathKey, pathValue := "PATH", ""
	for _, kv := range os.Environ() {
		key, value, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(key)
		switch {
		case upper == "PATH":
			pathKey, pathValue = key, value
		case upper == "ZERO_CONFIG_HOME", upper == "XDG_DATA_HOME", upper == "ZERO_LEAN", upper == "ZERO_DISABLE_MODELS_FETCH":
		default:
			env = append(env, kv)
		}
	}
	// The compiler kit also carries a small Unix toolbox; it goes last so its
	// "find" or "sort" never shadow the system's.
	front, back := []string{}, []string{}
	for _, dir := range inv.PathDirs {
		if strings.Contains(strings.ToLower(dir), "w64devkit") {
			back = append(back, dir)
		} else {
			front = append(front, dir)
		}
	}
	// Use only the matching Windows x64 runtime. Its standard library and
	// installed packages stay in the user's original portable directory.
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		helper := filepath.Join(filepath.Dir(dataDir), "engine", "python-3.13.15")
		for _, tool := range inv.Tools {
			if tool.ID != "python" || !tool.Ready || tool.Origin != "portable" || tool.Version != "3.13.15" {
				continue
			}
			if _, err := os.Stat(filepath.Join(helper, "python313.dll")); err != nil {
				continue
			}
			if _, err := os.Stat(filepath.Join(helper, "python.exe")); err != nil {
				continue
			}
			front = append([]string{helper}, front...)
			env = setEnv(env, "PYTHONHOME", filepath.Dir(tool.Path))
			env = setEnv(env, "PYTHONNOUSERSITE", "1")
			env = setEnv(env, "PYTHONDONTWRITEBYTECODE", "1")
			break
		}
	}
	// The Linux backpack is complete by itself: packages a person installed
	// for another Python or another R of the same series must not slip in.
	if runtime.GOOS == "linux" {
		for _, tool := range inv.Tools {
			if tool.Origin != "portable" {
				continue
			}
			switch tool.ID {
			case "python":
				env = setEnv(env, "PYTHONNOUSERSITE", "1")
			case "r":
				env = setEnv(env, "R_LIBS_USER", "NULL")
			}
		}
	}
	all := append(front, pathValue)
	all = append(all, back...)
	env = append(env,
		pathKey+"="+strings.Join(all, string(os.PathListSeparator)),
		"ZERO_CONFIG_HOME="+filepath.Join(dataDir, "motor-config"),
		"XDG_DATA_HOME="+filepath.Join(dataDir, "motor-datos"),
		"ZERO_LEAN=1",
		"ZERO_DISABLE_MODELS_FETCH=1",
		"PYTHONUTF8=1",
		"PYTHONIOENCODING=utf-8",
	)
	if inv.RuntimeDir != "" {
		if info, err := os.Stat(filepath.Join(inv.RuntimeDir, "go_workspace")); err == nil && info.IsDir() {
			env = append(env, "GOPATH="+filepath.Join(inv.RuntimeDir, "go_workspace"))
		}
		env = append(env, "GOTOOLCHAIN=local")
	}
	return env
}
