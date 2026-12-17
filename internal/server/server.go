// Package server exposes RunExecAi's state to its interface over HTTP on the
// loopback address. Every request must carry the token of this run.
package server

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/abxda/runexecai/internal/core"
)

// Server is the HTTP side of one running RunExecAi.
type Server struct {
	App      *core.App
	Token    string
	Port     int
	Web      embed.FS
	WebRoot  string
	OnQuit   func()
	OnUpdate func() // called once the new version is in place

	listener net.Listener
	http     *http.Server
}

type apiError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, apiError{Error: err.Error()})
}

func ok(w http.ResponseWriter) { writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) }

func decode(r *http.Request, v any) error {
	defer r.Body.Close()
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20)).Decode(v); err != nil {
		return errors.New("petición mal formada")
	}
	return nil
}

// Listen binds the loopback port. With retry it keeps trying for a while, for
// the moment a previous version is still letting go of the same port.
func (s *Server) Listen(retry bool) error {
	deadline := time.Now().Add(20 * time.Second)
	for {
		listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(s.Port))
		if err == nil {
			s.listener = listener
			s.Port = listener.Addr().(*net.TCPAddr).Port
			return nil
		}
		if !retry || time.Now().After(deadline) {
			return err
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// URL is the address of the interface.
func (s *Server) URL() string { return fmt.Sprintf("http://127.0.0.1:%d/", s.Port) }

// guard rejects anything not addressed to this server by its own page: another
// site open in the browser can neither read the token nor forge the Host.
func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if host != fmt.Sprintf("127.0.0.1:%d", s.Port) && host != fmt.Sprintf("localhost:%d", s.Port) {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+host {
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		token := r.Header.Get("X-Token")
		if token == "" {
			token = r.URL.Query().Get("t")
		}
		if subtle.ConstantTimeCompare([]byte(token), []byte(s.Token)) != 1 {
			http.Error(w, "falta el token", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// Serve runs until Close.
func (s *Server) Serve() error {
	mux := http.NewServeMux()
	static, err := fs.Sub(s.Web, s.WebRoot)
	if err != nil {
		return err
	}
	index, err := fs.ReadFile(static, "index.html")
	if err != nil {
		return err
	}
	files := http.FileServer(http.FS(static))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
			_, _ = w.Write([]byte(strings.ReplaceAll(string(index), "__TOKEN__", s.Token)))
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"app": "runexecai", "version": s.App.Version})
	})
	api := func(path string, handler http.HandlerFunc) { mux.HandleFunc("/api/"+path, s.guard(handler)) }

	api("state", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, s.App.Snapshot()) })
	api("events", s.events)
	api("settings", func(w http.ResponseWriter, r *http.Request) {
		var patch core.SettingsPatch
		if err := decode(r, &patch); err != nil {
			fail(w, err)
			return
		}
		if err := s.App.UpdateSettings(patch); err != nil {
			fail(w, err)
			return
		}
		ok(w)
	})
	api("model/test", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			URL, Key, Model string
			Save            bool
		}
		if err := decode(r, &in); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, s.App.TestModel(r.Context(), in.URL, in.Key, in.Model, in.Save))
	})
	api("tools/rescan", func(w http.ResponseWriter, r *http.Request) { s.App.RescanTools(); ok(w) })
	api("tools/check", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Path string }
		if err := decode(r, &in); err != nil {
			fail(w, err)
			return
		}
		missing, err := core.NeedsVisualCPP(in.Path)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"faltaVisualCPP": missing})
	})
	api("tools/install", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Path string }
		if err := decode(r, &in); err != nil {
			fail(w, err)
			return
		}
		if err := s.App.InstallBackpack(in.Path); err != nil {
			fail(w, err)
			return
		}
		ok(w)
	})
	api("conexion", func(w http.ResponseWriter, r *http.Request) {
		var in core.ConnectionChange
		if err := decode(r, &in); err != nil {
			fail(w, err)
			return
		}
		if err := s.App.ChangeConnection(in); err != nil {
			fail(w, err)
			return
		}
		ok(w)
	})
	api("habilidad", func(w http.ResponseWriter, r *http.Request) {
		var in core.SkillAction
		if err := decode(r, &in); err != nil {
			fail(w, err)
			return
		}
		if err := s.App.ChangeSkill(in); err != nil {
			fail(w, err)
			return
		}
		ok(w)
	})
	api("isolation/check", func(w http.ResponseWriter, r *http.Request) { go s.App.CheckIsolation(); ok(w) })
	api("fs/list", s.listDir)
	api("project/open", s.simple(func(in map[string]string) error { return s.App.OpenProjectPath(in["path"]) }))
	api("project/create", s.simple(func(in map[string]string) error { return s.App.CreateProject(in["parent"], in["name"]) }))
	api("project/close", s.simple(func(map[string]string) error { return s.App.CloseProject() }))
	api("project/forget", s.simple(func(in map[string]string) error { return s.App.ForgetProject(in["path"]) }))
	api("encargo", s.simple(func(in map[string]string) error { return s.App.Submit(in["text"]) }))
	api("stop", s.simple(func(map[string]string) error { s.App.Stop(); return nil }))
	api("queue/remove", s.simple(func(in map[string]string) error {
		index, _ := strconv.Atoi(in["index"])
		s.App.Unqueue(index)
		return nil
	}))
	api("permission", s.simple(func(in map[string]string) error { return s.App.Decide(in["id"], in["decision"]) }))
	api("autonomy", s.simple(func(in map[string]string) error { return s.App.SetLevel(in["level"], in["until"]) }))
	api("rules/revoke", s.simple(func(in map[string]string) error { s.App.RevokeRule(in["id"]); return nil }))
	api("web", s.simple(func(in map[string]string) error { return s.App.SetWeb(in["on"] == "true") }))
	api("session/new", s.simple(func(map[string]string) error { return s.App.NewSessionNow() }))
	api("session/compact", s.simple(func(map[string]string) error { return s.App.Compact() }))
	api("session/resume", s.simple(func(in map[string]string) error { return s.App.Resume(in["id"]) }))
	api("session/summarize", s.simple(func(in map[string]string) error { return s.App.Resummarize(in["id"]) }))
	api("sessions", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.App.Sessions(r.URL.Query().Get("q")))
	})
	api("session", func(w http.ResponseWriter, r *http.Request) {
		session, err := s.App.SessionDetail(r.URL.Query().Get("id"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, session)
	})
	api("undo/preview", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		plan, affected, err := s.App.UndoPreview(n)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"plan": plan, "encargos": affected})
	})
	api("undo", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ N int }
		if err := decode(r, &in); err != nil {
			fail(w, err)
			return
		}
		plan, err := s.App.Undo(in.N)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, plan)
	})
	api("file", s.withProject(func(w http.ResponseWriter, r *http.Request, p *core.Project) {
		preview, err := p.PreviewFile(r.URL.Query().Get("path"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, preview)
	}))
	api("raw", s.withProject(func(w http.ResponseWriter, r *http.Request, p *core.Project) {
		full, err := p.Resolve(r.URL.Query().Get("path"))
		kind := core.ImageType(full)
		if err != nil || kind == "" {
			http.Error(w, "no es una imagen del proyecto", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, full)
	}))
	api("diff", s.withProject(func(w http.ResponseWriter, r *http.Request, p *core.Project) {
		rel := p.Rel(r.URL.Query().Get("path"))
		before, touched := s.App.BeforeHash(rel)
		if !touched {
			fail(w, errors.New("el agente no ha cambiado este archivo en esta sesión"))
			return
		}
		lines, err := p.DiffAgainst(rel, before)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"lines": lines, "created": before == ""})
	}))
	api("open", s.withProject(func(w http.ResponseWriter, r *http.Request, p *core.Project) {
		var in struct{ Path, Mode string }
		if err := decode(r, &in); err != nil {
			fail(w, err)
			return
		}
		full, err := p.Resolve(in.Path)
		if err != nil {
			fail(w, err)
			return
		}
		if _, serr := os.Stat(full); serr != nil {
			fail(w, errors.New("ese archivo ya no está"))
			return
		}
		if in.Mode == "mostrar" {
			err = core.RevealPath(full)
		} else {
			err = core.OpenPath(full)
		}
		if err != nil {
			fail(w, errors.New("el sistema no pudo abrirlo"))
			return
		}
		ok(w)
	}))
	api("update/check", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.App.CheckUpdate(r.Context()))
	})
	api("update/install", func(w http.ResponseWriter, r *http.Request) {
		if err := s.App.InstallUpdate(context.Background()); err != nil {
			fail(w, err)
			return
		}
		ok(w)
		if s.OnUpdate != nil {
			go s.OnUpdate()
		}
	})
	api("quit", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, 4096))
		ok(w)
		if s.OnQuit != nil {
			go s.OnQuit()
		}
	})

	s.http = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	err = s.http.Serve(s.listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Close stops serving and frees the port.
func (s *Server) Close() {
	if s.http != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.http.Shutdown(ctx)
		_ = s.http.Close()
	}
}

func (s *Server) simple(action func(map[string]string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "usa POST", http.StatusMethodNotAllowed)
			return
		}
		in := map[string]string{}
		raw := map[string]any{}
		if r.ContentLength != 0 {
			if err := decode(r, &raw); err != nil {
				fail(w, err)
				return
			}
		}
		for key, value := range raw {
			in[key] = fmt.Sprint(value)
		}
		if err := action(in); err != nil {
			fail(w, err)
			return
		}
		ok(w)
	}
}

func (s *Server) withProject(handler func(http.ResponseWriter, *http.Request, *core.Project)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		project := s.App.ProjectOf()
		if project == nil {
			fail(w, errors.New("abre un proyecto primero"))
			return
		}
		handler(w, r, project)
	}
}

// events tells the page that state changed; the page then asks for it.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, canFlush := w.(http.Flusher)
	if !canFlush {
		http.Error(w, "sin streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ticks, cancel := s.App.Subscribe()
	defer cancel()
	fmt.Fprint(w, "data: hola\n\n")
	flusher.Flush()
	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticks:
			fmt.Fprint(w, "data: cambio\n\n")
		case <-keepAlive.C:
			fmt.Fprint(w, ": sigo aquí\n\n")
		}
		flusher.Flush()
	}
}

type dirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// listDir feeds the folder chooser: a browser cannot hand a page the real path
// of a folder, so the chooser is RunExecAi's own.
func (s *Server) listDir(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		if home, err := os.UserHomeDir(); err == nil {
			path = home
		} else {
			path = core.Roots()[0]
		}
	}
	path = filepath.Clean(path)
	entries, err := os.ReadDir(path)
	if err != nil {
		fail(w, errors.New("no se puede leer esa carpeta"))
		return
	}
	dirs := []dirEntry{}
	zips := []dirEntry{}
	showZIP := r.URL.Query().Get("zip") == "1"
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
			continue
		}
		isDir := entry.IsDir()
		if !isDir && entry.Type()&os.ModeSymlink != 0 {
			if info, serr := os.Stat(filepath.Join(path, name)); serr == nil {
				isDir = info.IsDir()
			}
		}
		if isDir {
			dirs = append(dirs, dirEntry{Name: name, Path: filepath.Join(path, name)})
		} else if showZIP && entry.Type().IsRegular() && strings.EqualFold(filepath.Ext(name), ".zip") {
			zips = append(zips, dirEntry{Name: name, Path: filepath.Join(path, name)})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name) })
	parent := filepath.Dir(path)
	if parent == path {
		parent = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": path, "parent": parent, "dirs": dirs, "zips": zips, "roots": core.Roots(), "sep": string(filepath.Separator)})
}
