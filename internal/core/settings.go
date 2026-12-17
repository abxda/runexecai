// Package core holds RunExecAi's state and behaviour: settings, projects,
// sessions, the engine process and the permission policy.
package core

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Autonomy levels. The engine always asks; RunExecAi answers by level and rule,
// so every decision is recorded and can be taken back.
const (
	LevelAsk     = "todo"     // ask before every file and every command
	LevelExecute = "ejecutar" // write inside the project alone; ask before commands
	LevelAuto    = "auto"     // write and run without asking
)

// Settings is what RunExecAi remembers between runs. It lives next to the
// executable (data/runexecai.json), so the whole folder is portable.
type Settings struct {
	SkillMode       string          `json:"habilidadesAutomaticas,omitempty"`
	SkillThreshold  float64         `json:"umbral,omitempty"`
	ModelURL        string          `json:"modelURL"`
	ModelName       string          `json:"modelName"`
	APIKey          string          `json:"apiKey,omitempty"`
	ContextWindow   int             `json:"contextWindow"`
	AutonomyDefault string          `json:"autonomyDefault"`
	MaxSteps        int             `json:"maxSteps"`
	ExtraDirs       []string        `json:"extraDirs"`
	Theme           string          `json:"theme"`
	TextSize        string          `json:"textSize"`
	RuntimeDir      string          `json:"runtimeDir,omitempty"`
	Isolation       string          `json:"isolation,omitempty"` // "" or auto: use the sandbox when it works; off: never
	UpdateCheck     *bool           `json:"updateCheck,omitempty"`
	Recent          []RecentProject `json:"recent"`
}

// RecentProject is one entry of the start screen.
type RecentProject struct {
	Path        string    `json:"path"`
	Name        string    `json:"name"`
	LastUsed    time.Time `json:"lastUsed"`
	LastEncargo string    `json:"lastEncargo,omitempty"`
	Sessions    int       `json:"sessions"`
	Entregables int       `json:"entregables"`
}

func defaultSettings() Settings {
	return Settings{
		ContextWindow:   0,
		AutonomyDefault: LevelAsk,
		MaxSteps:        40,
		ExtraDirs:       []string{},
		Theme:           "sistema",
		TextSize:        "normal",
		Recent:          []RecentProject{},
	}
}

// Store reads and writes the settings file.
type Store struct {
	mu   sync.Mutex
	dir  string
	data Settings
}

// OpenStore loads data/runexecai.json from dir, creating defaults when absent.
func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, data: defaultSettings()}
	raw, err := os.ReadFile(s.path())
	if err == nil {
		if jerr := json.Unmarshal(raw, &s.data); jerr != nil {
			// Keep the unreadable file aside instead of overwriting it.
			_ = os.Rename(s.path(), s.path()+".dañado")
			s.data = defaultSettings()
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	s.normalize()
	return s, nil
}

func (s *Store) path() string { return filepath.Join(s.dir, "runexecai.json") }

func (s *Store) normalize() {
	d := &s.data
	if d.AutonomyDefault != LevelAsk && d.AutonomyDefault != LevelExecute {
		d.AutonomyDefault = LevelAsk
	}
	if d.MaxSteps < 5 || d.MaxSteps > 300 {
		d.MaxSteps = 40
	}
	switch d.Theme {
	case "claro", "oscuro", "sistema":
	default:
		d.Theme = "sistema"
	}
	switch d.TextSize {
	case "pequeno", "normal", "grande":
	default:
		d.TextSize = "normal"
	}
	if d.ExtraDirs == nil {
		d.ExtraDirs = []string{}
	}
	if d.Recent == nil {
		d.Recent = []RecentProject{}
	}
}

// ChecksUpdates reports whether RunExecAi may ask GitHub for a newer version.
// It is on unless the person turned it off.
func (s Settings) ChecksUpdates() bool { return s.UpdateCheck == nil || *s.UpdateCheck }

// Get returns a copy of the settings.
func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data
	out.ExtraDirs = append([]string{}, s.data.ExtraDirs...)
	out.Recent = append([]RecentProject{}, s.data.Recent...)
	return out
}

// Update applies fn and saves.
func (s *Store) Update(fn func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.data)
	s.normalize()
	return writeJSON(s.path(), s.data)
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// ModelIsLocal reports whether the model server is on this machine or on a
// private network. The interface only says "red interna" when this is true.
func ModelIsLocal(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan") ||
		strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".intranet") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	// A bare host name with no dot only resolves inside a local network.
	return !strings.Contains(host, ".")
}

// engineConfig is the part of Zero's config.json that RunExecAi writes.
type engineConfig struct {
	Servers        map[string]engineServer `json:"mcpServers,omitempty"`
	ActiveProvider string                  `json:"activeProvider"`
	Providers      []engineProvider        `json:"providers"`
	MaxTurns       int                     `json:"maxTurns"`
	Sandbox        engineSandbox           `json:"sandbox"`
}

type engineProvider struct {
	Name            string `json:"name"`
	Kind            string `json:"provider_kind"`
	CatalogID       string `json:"catalogID"`
	BaseURL         string `json:"baseURL"`
	APIKeyEnv       string `json:"apiKeyEnv"`
	APIFormat       string `json:"apiFormat"`
	AuthHeaderValue string `json:"authHeaderValue"`
	Model           string `json:"model"`
}

type engineSandbox struct {
	Enabled              bool     `json:"enabled"`
	AdditionalWriteRoots []string `json:"additionalWriteRoots,omitempty"`
}

// WriteEngineConfig applies the verified sandbox choice.
func WriteEngineConfig(configHome string, set Settings, sandbox bool, connections ...map[string]engineServer) error {
	key := strings.TrimSpace(set.APIKey)
	if key == "" {
		key = "no-key"
	}
	cfg := engineConfig{
		ActiveProvider: "runexecai",
		Providers: []engineProvider{{
			Name: "runexecai", Kind: "openai-compatible", CatalogID: "custom-openai-compatible",
			BaseURL: set.ModelURL, APIKeyEnv: "RUNEXECAI_UNUSED_API_KEY", APIFormat: "chat-completions",
			AuthHeaderValue: "Bearer " + key, Model: set.ModelName,
		}},
		MaxTurns: set.MaxSteps,
		Sandbox:  engineSandbox{Enabled: sandbox, AdditionalWriteRoots: set.ExtraDirs},
	}
	if len(connections) > 0 {
		cfg.Servers = connections[0]
	}
	return writeJSON(filepath.Join(configHome, "zero", "config.json"), cfg)
}
