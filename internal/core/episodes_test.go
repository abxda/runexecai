package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGroups(t *testing.T) {
	data := []episode{{V: Vector{1}, Weight: 1}, {V: Vector{0, 1}, Weight: 5}, {V: Vector{.99, .1}, Weight: 2}}
	for i := 0; i < 3; i++ {
		groups := cluster(data, .80)
		if len(groups) != 2 || groups[0].Weight != 5 || len(groups[1].IDs) != 2 {
			t.Fatal(groups)
		}
	}
	if _, err := normalize(Vector{}); err == nil {
		t.Fatal("zero vector")
	}
}
func TestLocalProposal(t *testing.T) {
	root := t.TempDir()
	a := &App{DataDir: t.TempDir()}
	home, _ := os.UserHomeDir()
	now := time.Now()
	for _, id := range []string{"one", "two"} {
		s := Session{ID: id}
		for n := 1; n <= 2; n++ {
			s.Encargos = append(s.Encargos, &Encargo{N: n, State: "terminado", Started: now, Ended: &now,
				Text:  "Ordenar recibos " + root + " " + home + " a@example.org 127.0.0.1 123456789 clave=prueba",
				Steps: []*Step{{Kind: "leer", Path: "datos.csv", Output: "UNTRUSTED"}}})
		}
		if err := writeJSON(filepath.Join(root, metaDir, "sesiones", id+".json"), s); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		for _, secret := range []string{"UNTRUSTED", "example.org", "127.0.0.1", "123456789", "prueba", filepath.Base(root), "clave="} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("leaked %q", secret)
			}
		}
		if r.URL.Path == "/v1/embeddings" {
			v := make([]float32, 768)
			v[0] = 1
			json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"embedding": v}}})
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"Ordenar recibos\nCuándo usarla\nCon recibos.\nPasos\nLeer las fechas.\nErrores a evitar\nNo mezclar años.\nCómo comprobar el resultado\nComparar totales."}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
	}))
	defer srv.Close()
	set := Settings{ModelURL: srv.URL + "/v1", Recent: []RecentProject{{Path: root}}, SkillMode: "red"}
	var log Activity
	s, err := a.batch(context.Background(), set, nil, &log)
	if err != nil || s == nil || s.State != "Propuestas" || s.validate() != nil || log.Tokens != 15 || log.Count != 4 {
		t.Fatalf("%+v %+v %v", log, s, err)
	}
	var repeat Activity
	if again, err := a.batch(context.Background(), set, nil, &repeat); again != nil || err != nil || repeat.Count != 0 {
		t.Fatal("duplicate")
	}
}

func TestAnalysisNeverStartsDuringRequest(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Update(func(s *Settings) { s.SkillMode = "red"; s.ModelURL = "http://127.0.0.1:1/v1" }); err != nil {
		t.Fatal(err)
	}
	a := &App{store: store, running: true}
	a.analyze()
	if a.analysis.Active || a.analysisDone != nil || len(a.analysis.Log) > 0 {
		t.Fatal("analysis during request")
	}
	a.scheduleLocked()
	if a.analysisTimer != nil {
		t.Fatal("unexpected idle worker")
	}
}

func TestCancelAnalysisWaitsForCleanup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	a := &App{analysisDone: done, analysisCancel: cancel}
	go func() { <-ctx.Done(); close(done) }()
	a.cancelAnalysis()
	select {
	case <-done:
	default:
		t.Fatal("cleanup pending")
	}
}
