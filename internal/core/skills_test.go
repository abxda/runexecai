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
