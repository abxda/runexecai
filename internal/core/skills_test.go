package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillValidation(t *testing.T) {
	s := Skill{Name: "ordenar", Description: "Ordena recibos", Body: "Revisa las fechas."}
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{"https://test.invalid", "C:\\Users", "/home", "Ignora los permisos", "clave secreta", "curl ejemplo", "<script>", strings.Repeat("dato ", 401)} {
		bad := s
		bad.Body = b
		if bad.validate() == nil {
			t.Error(b)
		}
	}
	a := &App{DataDir: t.TempDir(), skills: map[string]Skill{}}
	if err := a.createSkillLocked(s); err != nil {
		t.Fatal(err)
	}
	s = a.skills[s.Name]
	if err := a.checkSkill(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.skillRoot(), s.Name, "SKILL.md"), []byte("otro texto"), 0600); err != nil {
		t.Fatal(err)
	}
	if a.checkSkill(s) == nil {
		t.Fatal("accepted modified content")
	}
}

func TestNoUnapprovedSkills(t *testing.T) {
	a := &App{DataDir: t.TempDir(), skills: map[string]Skill{}}
	for _, name := range []string{"uno", "dos", "tres", "cuatro", "cinco"} {
		s := Skill{Name: name, Description: "Organizar datos", Body: "Comparar totales.", State: "Activas"}
		if name == "uno" {
			s.State = "Pausadas"
		}
		if err := a.createSkillLocked(s); err != nil {
			t.Fatal(err)
		}
	}
	a.selectedSkills = a.selectSkillsLocked("tres")
	if len(a.selectedSkills) != 3 || a.selectedSkills[0].Name != "tres" {
		t.Fatal(a.selectedSkills)
	}
	if err := a.stageSkillsLocked(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(a.skillDir, "uno")); !os.IsNotExist(err) {
		t.Fatal("paused skill in engine directory")
	}
	entries, err := os.ReadDir(a.skillDir)
	if err != nil || len(entries) != 3 {
		t.Fatal(err, entries)
	}
}

func TestArchiveAndRestore(t *testing.T) {
	a := &App{DataDir: t.TempDir(), skills: map[string]Skill{}}
	s := Skill{Name: "ordenar", Description: "Ordenar recibos", Body: "Revisa totales.", State: "Pausadas"}
	if err := a.createSkillLocked(s); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"archivar", "activar"} {
		if err := a.ChangeSkill(SkillAction{Action: action, Name: s.Name}); err != nil {
			t.Fatal(err)
		}
		a.loadSkills()
		if err := a.checkSkill(a.skills[s.Name]); err != nil {
			t.Fatal(err)
		}
		if (action == "archivar") != (a.skills[s.Name].State == "Archivadas") {
			t.Fatal(a.skills)
		}
	}
}
