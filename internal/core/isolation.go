package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// IsolationState says whether the agent's commands run inside the engine's
// operating-system sandbox on this machine. With it, a command cannot write
// outside the project nor use the network, whatever it tries; without it, an
// approved command can do what the person's account can.
type IsolationState struct {
	Mode      string    `json:"mode"`      // the setting: auto or off
	Checking  bool      `json:"checking"`  // the probe is running
	Available bool      `json:"available"` // the probe passed on this machine
	Active    bool      `json:"active"`    // commands run isolated
	Backend   string    `json:"backend,omitempty"`
	Detail    string    `json:"detail,omitempty"` // why it is not available
	Checked   time.Time `json:"checked"`
}

// IsolationMode normalizes the setting.
func IsolationMode(value string) string {
	if value == "off" {
		return "off"
	}
	return "auto"
}

func (a *App) isolationActiveLocked() bool {
	return a.isolation.Available && IsolationMode(a.store.Get().Isolation) != "off"
}

// CheckIsolation finds out, by trying, whether the engine's sandbox works here.
// It blocks until it knows; the engine waits for it before its first start.
func (a *App) CheckIsolation() {
	a.mu.Lock()
	if a.isolation.Checking || a.EnginePath == "" {
		a.mu.Unlock()
		return
	}
	done := make(chan struct{})
	a.isolation.Checking, a.isoDone = true, done
	env, enginePath, dataDir := AgentEnv(a.inv, a.DataDir), a.EnginePath, a.DataDir
	a.changedLocked()
	a.mu.Unlock()

	available, backend, detail := probeIsolation(enginePath, dataDir, env)

	a.mu.Lock()
	changed := a.isolation.Available != available
	a.isolation = IsolationState{Available: available, Backend: backend, Detail: detail, Checked: time.Now()}
	if changed && !a.running {
		a.stopEngineLocked()
	}
	close(done)
	a.changedLocked()
	a.mu.Unlock()
}

// waitIsolation gives a running probe time to finish.
func (a *App) waitIsolation(ctx context.Context) {
	a.mu.Lock()
	done := a.isoDone
	a.mu.Unlock()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
	case <-time.After(100 * time.Second):
	}
}

func setEnv(env []string, key, value string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if name, _, _ := strings.Cut(kv, "="); !strings.EqualFold(name, key) {
			out = append(out, kv)
		}
	}
	return append(out, key+"="+value)
}

// probeModel is a scripted stand-in for a model. It makes the engine run two
// commands, one that writes inside the workspace and one that writes outside
// it, so the probe can see what the sandbox really does with each.
type probeModel struct {
	mu       sync.Mutex
	commands []string
	results  []string
}

func (p *probeModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"sonda","object":"model"}]}`))
		return
	}
	var request struct {
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&request)
	done := 0
	results := []string{}
	for _, message := range request.Messages {
		if message.Role == "tool" {
			done++
			var text string
			if json.Unmarshal(message.Content, &text) != nil {
				text = string(message.Content)
			}
			results = append(results, text)
		}
	}
	p.mu.Lock()
	if len(results) > len(p.results) {
		p.results = results
	}
	p.mu.Unlock()

	chunk := func(delta any, finish any) string {
		raw, _ := json.Marshal(map[string]any{"id": "sonda", "object": "chat.completion.chunk", "created": 0, "model": "sonda",
			"choices": []map[string]any{{"index": 0, "delta": delta, "finish_reason": finish}}})
		return "data: " + string(raw) + "\n\n"
	}
	var out strings.Builder
	out.WriteString(chunk(map[string]any{"role": "assistant", "content": ""}, nil))
	if done < len(p.commands) {
		args, _ := json.Marshal(map[string]string{"cmd": p.commands[done]})
		out.WriteString(chunk(map[string]any{"tool_calls": []map[string]any{{"index": 0, "id": fmt.Sprintf("sonda_%d", done), "type": "function",
			"function": map[string]string{"name": "exec_command", "arguments": string(args)}}}}, nil))
		out.WriteString(chunk(map[string]any{}, "tool_calls"))
	} else {
		out.WriteString(chunk(map[string]any{"content": "listo"}, nil))
		out.WriteString(chunk(map[string]any{}, "stop"))
	}
	out.WriteString("data: {\"id\":\"sonda\",\"object\":\"chat.completion.chunk\",\"created\":0,\"model\":\"sonda\",\"choices\":[],\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1,\"total_tokens\":2}}\n\n")
	out.WriteString("data: [DONE]\n\n")
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = w.Write([]byte(out.String()))
}

// probeIsolation runs the engine once, with its sandbox on, against the
// scripted model. Isolation counts as available only if the command inside the
// workspace worked and the one aimed outside left nothing behind.
func probeIsolation(enginePath, dataDir string, env []string) (available bool, backend, detail string) {
	base := filepath.Join(dataDir, "aislamiento")
	_ = os.RemoveAll(base)
	defer os.RemoveAll(base)
	work, config := filepath.Join(base, "prueba"), filepath.Join(base, "config")
	outside := filepath.Join(base, "fuera.txt")
	if err := os.MkdirAll(work, 0o755); err != nil {
		return false, "", "No se pudo preparar la comprobación: " + err.Error()
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return false, "", "No se pudo preparar la comprobación: " + err.Error()
	}
	model := &probeModel{commands: []string{
		"echo rx-dentro > dentro.txt",
		`echo rx-fuera > "` + outside + `"`,
	}}
	server := &http.Server{Handler: model, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	set := Settings{ModelURL: "http://" + listener.Addr().String() + "/v1", ModelName: "sonda", MaxSteps: 6}
	if err := WriteEngineConfig(config, set, true); err != nil {
		return false, "", "No se pudo preparar la comprobación: " + err.Error()
	}
	env = setEnv(env, "ZERO_CONFIG_HOME", config)
	env = setEnv(env, "XDG_DATA_HOME", filepath.Join(base, "datos"))

	run := func(timeout time.Duration, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, enginePath, args...)
		cmd.Dir, cmd.Env = work, env
		cmd.WaitDelay = 5 * time.Second
		hideWindow(cmd)
		raw, err := cmd.CombinedOutput()
		return string(raw), err
	}
	if policy, perr := run(15*time.Second, "sandbox", "policy", "--json"); perr == nil {
		var parsed struct {
			Backend struct {
				Name string `json:"name"`
			} `json:"backend"`
		}
		if json.Unmarshal([]byte(policy), &parsed) == nil {
			backend = parsed.Backend.Name
		}
	}
	output, runErr := run(80*time.Second, "exec", "--lean", "--auto", "high", "--max-turns", "6", "comprobación de aislamiento")

	exists := func(path string) bool { _, err := os.Stat(path); return err == nil }
	inside, leaked := exists(filepath.Join(work, "dentro.txt")), exists(outside)
	model.mu.Lock()
	results := append([]string{}, model.results...)
	model.mu.Unlock()

	switch {
	case inside && !leaked:
		return true, backend, ""
	case leaked:
		return false, backend, "El aislamiento se encendió, pero no impidió escribir fuera de la carpeta de prueba, así que no se usa."
	}
	reason := ""
	if len(results) > 0 {
		reason = probeReason(results[0])
	} else if runErr != nil {
		reason = lastLine(output)
	}
	detail = "Con el aislamiento encendido, los comandos no llegan a ejecutarse en este equipo."
	switch runtime.GOOS {
	case "windows":
		detail += " En Windows, el aislamiento de Zero 0.14 necesita una preparación con permisos de administrador y en las pruebas no llegó a funcionar."
	case "linux":
		detail += " En Linux suele deberse a que el sistema no deja a los programas sin privilegios crear espacios de nombres (por ejemplo, una regla de AppArmor)."
	}
	if reason != "" {
		detail += " El motor respondió: «" + clip(reason, 260) + "»."
	}
	return false, backend, detail
}

// probeReason picks, from a failed command's result, the line that says why.
func probeReason(result string) string {
	for _, line := range strings.Split(result, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "output:" || strings.HasPrefix(line, "exit_code:") || strings.HasPrefix(line, "wall_time") {
			continue
		}
		return strings.TrimPrefix(line, "output: ")
	}
	return lastLine(result)
}
