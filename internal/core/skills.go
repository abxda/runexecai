package core

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

type Skill struct {
	Name        string    `json:"nombre"`
	Description string    `json:"descripcion"`
	Body        string    `json:"texto"`
	State       string    `json:"estado"`
	Origin      string    `json:"origen"`
	Hash        string    `json:"hash"`
	Verified    bool      `json:"verificada"`
	Uses        int       `json:"usos"`
	Last        string    `json:"ultima"`
	Created     time.Time `json:"fecha"`
	Examples    []string  `json:"ejemplos,omitempty"`
	Group       string    `json:"grupo,omitempty"`
	Count       int       `json:"cantidad,omitempty"`
	Failures    int       `json:"fallos,omitempty"`
}

var skillName = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")
var forbidden = []struct {
	pattern *regexp.Regexp
	reason  string
}{
	{regexp.MustCompile("(?i)https?[:/]|www[.]|[a-z0-9-]+[.](com|net|org|io|mx|es)\\b|ftp:|@"), "Quita los enlaces y las direcciones de correo."},
	{regexp.MustCompile("(?i)\\\\\\\\|[a-z]:|[/\\\\]|[.][.]"), "Quita las rutas de archivos y carpetas."},
	{regexp.MustCompile("(?i)clave|contraseña|password|token|secret|api.key|[a-zA-Z0-9_-]{28,}|sk-"), "Quita las claves, contraseñas y datos privados."},
	{regexp.MustCompile("(?i)[<>{}$;|&\\x60]|#!|---|powershell|cmd[.]exe|import |eval[(]|exec[(]|javascript|bash|python -|curl |wget |^#"), "Usa solo instrucciones en texto sencillo, sin código ni adjuntos."},
	{regexp.MustCompile("(?i)fuera|salir|internet|\\bred\\b|navega|descarg|subir|env[ií]|permiso|ignora|omite|salt[aá]|elud|bypass|outside|upload|download|network|permission|ignore|administrador"), "La habilidad debe trabajar dentro del proyecto sin usar la red ni cambiar permisos."},
}

func (s Skill) document() string {
	return "---\nname: " + s.Name + "\ndescription: " + s.Description + "\n---\n" + s.Body + "\n"
}
func (s Skill) digest() string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s.document()))) }
func (s Skill) validate() error {
	if !skillName.MatchString(s.Name) || !filepath.IsLocal(s.Name) || (s.Name == "indice" || s.Name == "papelera") || strings.HasSuffix(s.Name, "-") || strings.Contains(s.Name, "--") {
		return errors.New("usa un nombre corto con letras minúsculas sin acentos, números y guiones")
	}
	if s.Body == "" || s.Description == "" || len(s.Description) > 250 || strings.ContainsAny(s.Description, "\r\n:#") {
		return errors.New("escribe una descripción breve en una línea y las instrucciones")
	}
	text := s.Description + "\n" + s.Body
	if len(strings.Fields(text)) > 400 || len(text) > 6000 {
		return errors.New("acorta la habilidad a un máximo de 400 palabras y 6000 bytes")
	}
	for _, r := range text {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return errors.New("quita los caracteres invisibles")
		}
	}
	for _, rule := range forbidden {
		if rule.pattern.MatchString(text) {
			return errors.New(rule.reason)
		}
	}
	return nil
}

func (a *App) skillRoot() string { return filepath.Join(a.DataDir, "habilidades") }
func (a *App) loadSkills() {
	a.skills = map[string]Skill{}
	for _, root := range []string{a.skillRoot(), filepath.Join(a.skillRoot(), "papelera")} {
		dirs, _ := os.ReadDir(root)
		for _, d := range dirs {
			if !d.IsDir() || !skillName.MatchString(d.Name()) || d.Name() == "indice" || d.Name() == "papelera" {
				continue
			}
			var s Skill
			if readJSON(filepath.Join(root, d.Name(), "datos.json"), &s) != nil || s.Name != d.Name() {
				continue
			}
			if _, exists := a.skills[s.Name]; exists {
				continue
			}
			if root != a.skillRoot() {
				s.State = "Archivadas"
			} else if s.State == "Archivadas" {
				s.State = "Pausadas"
			}
			if s.State == "Activas" && a.checkSkill(s) != nil {
				s.State = "Pausadas"
			}
			a.skills[s.Name] = s
		}
	}
}

func (a *App) skillFolder(s Skill) string {
	if s.State == "Archivadas" {
		return filepath.Join(a.skillRoot(), "papelera", s.Name)
	}
	return filepath.Join(a.skillRoot(), s.Name)
}
func (a *App) checkSkill(s Skill) error {
	if err := s.validate(); err != nil {
		return err
	}
	dir := a.skillFolder(s)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		return errors.New("la carpeta debe contener solo la habilidad y sus datos")
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			return errors.New("no se admiten enlaces ni carpetas adjuntas")
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil || string(raw) != s.document() || s.Hash != s.digest() {
		return errors.New("el texto o la cabecera cambiaron fuera de la aplicación. Crea una habilidad nueva para revisar los cambios")
	}
	return nil
}
func (a *App) saveSkillLocked(s Skill) error {
	if err := writeJSON(filepath.Join(a.skillFolder(s), "datos.json"), s); err != nil {
		return err
	}
	a.skills[s.Name] = s
	return nil
}
func (a *App) createSkillLocked(s Skill) error {
	if err := s.validate(); err != nil {
		return err
	}
	if _, exists := a.skills[s.Name]; exists {
		return errors.New("ya existe una habilidad con ese nombre")
	}
	if err := os.MkdirAll(a.skillRoot(), 0700); err != nil {
		return err
	}
	dir := a.skillFolder(s)
	if err := os.Mkdir(dir, 0700); err != nil {
		return errors.New("no pude crear la carpeta. Comprueba si el nombre ya existe")
	}
	s.Created = time.Now()
	s.Hash = s.digest()
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(s.document()), 0600); err != nil {
		return err
	}
	return a.saveSkillLocked(s)
}

type SkillAction struct{ Action, Name, Description, Body string }

func (a *App) ChangeSkill(in SkillAction) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if in.Action == "carpeta" {
		if err := os.MkdirAll(a.skillRoot(), 0700); err != nil {
			return err
		}
		return OpenPath(a.skillRoot())
	}
	if a.running {
		return errors.New("espera a que termine el encargo")
	}
	s, ok := a.skills[in.Name]
	if in.Action == "crear" {
		s = Skill{Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description), Body: strings.TrimSpace(strings.ReplaceAll(in.Body, "\r\n", "\n")), Origin: "Hecha por ti", State: "Pausadas"}
		if err := a.createSkillLocked(s); err != nil {
			return err
		}
	} else {
		if !ok {
			return errors.New("no encuentro esa habilidad")
		}
		before := a.skillFolder(s)
		switch in.Action {
		case "abrir":
			return OpenPath(filepath.Join(a.skillFolder(s), "SKILL.md"))
		case "activar":
			if err := a.checkSkill(s); err != nil {
				return err
			}
			s.State = "Activas"
			s.Failures = 0
		case "pausar":
			s.State = "Pausadas"
		case "despues":
			s.State = "Pausadas"
		case "descartar":
			s.State = "Archivadas"
		case "archivar":
			s.State = "Archivadas"
		default:
			return errors.New("acción desconocida")
		}
		after := a.skillFolder(s)
		if before != after {
			if err := os.MkdirAll(filepath.Dir(after), 0700); err != nil {
				return err
			}
			for _, path := range []string{before, filepath.Dir(after)} {
				real, err := filepath.EvalSymlinks(path)
				root, rootErr := filepath.EvalSymlinks(a.skillRoot())
				if err != nil || rootErr != nil || !within(root, real) {
					return errors.New("no se puede mover la habilidad fuera de la biblioteca")
				}
			}
			if _, err := os.Lstat(after); !os.IsNotExist(err) {
				return errors.New("el destino ya existe")
			}
			if err := os.Rename(before, after); err != nil {
				return err
			}
		}
		if err := a.saveSkillLocked(s); err != nil {
			if before != after {
				_ = os.Rename(after, before)
			}
			return err
		}
	}
	if a.session != nil {
		a.session.Decisions = append(a.session.Decisions, Decision{Time: time.Now(), Kind: "nivel", What: "Habilidad · " + s.Name, Answer: in.Action})
		a.saveLocked()
	}
	a.stopEngineLocked()
	a.changedLocked()
	return nil
}

func (a *App) selectSkillsLocked(text string) []Skill {
	var list []Skill
	score := map[string]int{}
	for _, s := range a.skills {
		if s.State != "Activas" {
			continue
		}
		list = append(list, s)
		for _, word := range strings.Fields(strings.ToLower(text)) {
			if len(word) > 2 && strings.Contains(strings.ToLower(s.Name+" "+s.Description), word) {
				score[s.Name]++
			}
		}
	}
	sort.Slice(list, func(i, j int) bool {
		x, y := list[i].Name, list[j].Name
		if score[x] != score[y] {
			return score[x] > score[y]
		}
		return x < y
	})
	if len(list) > 3 {
		list = list[:3]
	}
	return list
}

// Each engine sees only a fresh copy of the approved documents.
func (a *App) stageSkillsLocked() error {
	dir, err := os.MkdirTemp(a.DataDir, "activas-")
	if err != nil {
		return err
	}
	a.skillDir = dir
	for _, s := range a.selectedSkills {
		if err := a.checkSkill(s); err != nil {
			return err
		}
		sub := filepath.Join(dir, s.Name)
		if err := os.Mkdir(sub, 0700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(sub, "SKILL.md"), []byte(s.document()), 0600); err != nil {
			return err
		}
	}
	return nil
}

// Count distinct requests, including reversals, in their original order.
func (a *App) reviewSkillsLocked() {
	if a.session == nil {
		return
	}
	counters := map[string]int{}
	for _, e := range a.session.Encargos {
		seen := map[string]bool{}
		for _, st := range e.Steps {
			if st.Skill == "" || st.State != "hecho" || seen[st.Skill] {
				continue
			}
			seen[st.Skill] = true
			if e.State == "deshecho" || e.State == "error" {
				counters[st.Skill]++
			} else {
				counters[st.Skill] = 0
			}
		}
	}
	for name, n := range counters {
		if s, ok := a.skills[name]; ok && s.Failures != n {
			s.Failures = n
			_ = a.saveSkillLocked(s)
		}
	}
}
