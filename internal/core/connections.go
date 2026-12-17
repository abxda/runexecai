package core

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Action struct {
	Name  string `json:"nombre"`
	Label string `json:"etiqueta"`
}
type Connection struct {
	Tokens  int      `json:"tokens,omitempty"`
	Name    string   `json:"nombre"`
	Remote  bool     `json:"deRed"`
	Address string   `json:"direccion"`
	Args    []string `json:"argumentos,omitempty"`
	Actions []Action `json:"acciones"`
	Enabled []string `json:"encendidas,omitempty"`
}
type ConnectionChange struct {
	Operation string `json:"operacion"`
	Connection
}
type engineServer struct {
	Type    string   `json:"type"`
	Command string   `json:"command,omitempty"`
	Args    []string `json:"args,omitempty"`
	URL     string   `json:"url,omitempty"`
}

var serverName = regexp.MustCompile("^[a-z][a-z0-9]{0,29}$")
var actionName = regexp.MustCompile("^[a-z][a-z0-9_]{0,49}$")

func (c Connection) valid() error {
	if !serverName.MatchString(c.Name) || c.Name == "exa" {
		return errors.New("usa un nombre de conexión con letras minúsculas y números, distinto de exa")
	}
	if c.Remote {
		u, err := url.Parse(c.Address)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(c.Args) > 0 {
			return errors.New("usa una dirección HTTPS sin claves, parámetros ni argumentos locales")
		}
	} else {
		info, err := os.Stat(c.Address)
		if !filepath.IsAbs(c.Address) || err != nil || !info.Mode().IsRegular() {
			return errors.New("indica la ruta completa de un programa instalado y de confianza")
		}
	}
	if len(c.Actions) == 0 {
		return errors.New("indica al menos una acción")
	}
	seen := map[string]bool{}
	for _, act := range c.Actions {
		if !actionName.MatchString(act.Name) || strings.HasSuffix(act.Name, "_") || seen[act.Name] || strings.TrimSpace(act.Label) == "" || len(act.Label) > 100 || strings.ContainsAny(act.Label, "\r\n") {
			return errors.New("cada acción necesita un identificador distinto en minúsculas y un nombre sencillo")
		}
		seen[act.Name] = true
	}
	return nil
}
func (a *App) disconnectLocked() {
	for i := range a.connections {
		a.connections[i].Enabled = nil
		a.connections[i].Tokens = 0
	}
}
func (a *App) ChangeConnection(in ConnectionChange) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running {
		return errors.New("espera a que termine el encargo")
	}
	pos := -1
	for i, c := range a.connections {
		if c.Name == in.Name {
			pos = i
		}
	}
	switch in.Operation {
	case "crear":
		if pos >= 0 {
			return errors.New("esa conexión ya existe")
		}
		if err := in.valid(); err != nil {
			return err
		}
		in.Enabled = nil
		in.Tokens = 0
		saved := append([]Connection{}, a.connections...)
		saved = append(saved, in.Connection)
		for i := range saved {
			saved[i].Enabled = nil
			saved[i].Tokens = 0
		}
		if err := writeJSON(filepath.Join(a.DataDir, "conexiones.json"), saved); err != nil {
			return err
		}
		a.connections = append(a.connections, in.Connection)
	case "encender", "apagar":
		if pos < 0 || a.session == nil || a.project == nil {
			return errors.New("abre un proyecto y elige una conexión")
		}
		c := a.connections[pos]
		var enabled []string
		if in.Operation == "encender" {
			if err := c.valid(); err != nil {
				return err
			}
			if !c.Remote && within(a.project.Root, c.Address) {
				return errors.New("elige un programa instalado fuera del proyecto")
			}
			for _, name := range in.Enabled {
				for _, act := range c.Actions {
					if name == act.Name {
						enabled = append(enabled, name)
						break
					}
				}
			}
			if len(enabled) == 0 || len(enabled) != len(in.Enabled) {
				return errors.New("elige las acciones permitidas")
			}
			sort.Strings(enabled)
		}
		a.connections[pos].Enabled = enabled
		a.connections[pos].Tokens = 0
		a.session.Decisions = append(a.session.Decisions, Decision{Time: time.Now(), Kind: "nivel", What: "Conexión · " + c.Name, Answer: in.Operation, Detail: strings.Join(enabled, ", ")})
		a.saveLocked()
		a.stopEngineLocked()
	default:
		return errors.New("acción desconocida")
	}
	a.changedLocked()
	return nil
}
func (a *App) serversLocked() (map[string]engineServer, []string) {
	servers := map[string]engineServer{}
	var names []string
	for _, c := range a.connections {
		if len(c.Enabled) == 0 {
			continue
		}
		if c.Remote {
			servers[c.Name] = engineServer{Type: "http", URL: c.Address}
		} else {
			servers[c.Name] = engineServer{Type: "stdio", Command: c.Address, Args: c.Args}
		}
		for _, action := range c.Enabled {
			names = append(names, "mcp_"+c.Name+"_"+action)
		}
	}
	return servers, names
}
func (a *App) connectionLocked(tool string) (Connection, Action, bool) {
	for _, c := range a.connections {
		for _, name := range c.Enabled {
			if tool == "mcp_"+c.Name+"_"+name {
				for _, action := range c.Actions {
					if action.Name == name {
						return c, action, true
					}
				}
			}
		}
	}
	return Connection{}, Action{}, false
}
