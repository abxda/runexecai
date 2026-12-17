package core

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMentionsOutside(t *testing.T) {
	project := filepath.Join(t.TempDir(), "proyecto")
	allowed := []string{project}
	inside := []string{
		"ls -la",
		"python analisis.py --salida resultados/tabla.csv",
		"Rscript modelo.R > salida.txt 2>/dev/null",
		"python " + filepath.Join(project, "datos", "limpiar.py"),
		"go build ./...",
		"git status",
		"echo 50% listo",
		"python -c \"print(6*7)\"",
	}
	outside := []string{
		"cat ../otro/secreto.txt",
		"cd .. && ls",
		"ls ~/Documentos",
		"cat $HOME/.ssh/id_rsa",
		"type %USERPROFILE%\\Documents\\x.txt",
		"Get-Content $env:APPDATA\\algo.json",
		"dir C:\\Users",
		"dir D:",
		"python script.py --out=C:/Temp/x.csv",
	}
	if runtime.GOOS != "windows" {
		outside = append(outside, "rm -rf /", "cat /etc/passwd", "cp datos.csv /tmp/x.csv", "ls /")
	} else {
		outside = append(outside, "dir \\Windows", "copy datos.csv \\\\servidor\\compartida\\")
		inside = append(inside, "cmd /c dir")
	}
	for _, cmd := range inside {
		if mentionsOutside(cmd, allowed) {
			t.Errorf("no debería pedir permiso extra: %q", cmd)
		}
	}
	for _, cmd := range outside {
		if !mentionsOutside(cmd, allowed) {
			t.Errorf("debería pedir permiso, nombra algo de fuera: %q", cmd)
		}
	}
}

func TestSessionRuleNeedsASimpleCommand(t *testing.T) {
	for cmd, want := range map[string]bool{
		"ls -la":                 true,
		"python analisis.py":     true,
		"ls; rm -rf datos":       false,
		"ls && curl example.com": false,
		"ls | sh":                false,
		"echo $(cat clave.txt)":  false,
		"echo `whoami`":          false,
		"ls > lista.txt":         false,
		"ls\nrm x":               false,
		"":                       false,
	} {
		if got := simpleCommand(cmd); got != want {
			t.Errorf("simpleCommand(%q) = %v, se esperaba %v", cmd, got, want)
		}
	}
	for cmd, want := range map[string]string{
		"python3 a.py":                        "python",
		`"C:\runtime\python\python.exe" a.py`: "python",
		"/usr/bin/git status":                 "git",
		"Rscript.exe modelo.R":                "rscript",
	} {
		if got := commandName(cmd); got != want {
			t.Errorf("commandName(%q) = %q, se esperaba %q", cmd, got, want)
		}
	}
}

func TestWithin(t *testing.T) {
	root := filepath.Join(t.TempDir(), "p")
	if !within(root, filepath.Join(root, "a", "b.txt")) || !within(root, root) {
		t.Error("lo de dentro debe contar como dentro")
	}
	if within(root, filepath.Join(root, "..", "otro")) || within(root, root+"-vecino") {
		t.Error("lo de fuera no debe contar como dentro")
	}
}

func TestConnectionRequestsEveryTime(t *testing.T) {
	a := &App{level: LevelAuto}
	for _, kind := range []string{"execute", "edit", "other"} {
		ask := a.describeLocked(toolCallView{Kind: kind, Meta: map[string]json.RawMessage{toolNameKey: json.RawMessage(`"mcp_prueba_echo"`)}})
		if a.policyLocked(ask) != "" || ask.isExec || ask.isWrite {
			t.Fatal("connection covered by unrelated rule")
		}
	}
}
