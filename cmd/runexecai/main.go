// RunExecAi: direct an AI agent's work on a folder, without editing code.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	runexecai "github.com/abxda/runexecai"
	"github.com/abxda/runexecai/internal/core"
	"github.com/abxda/runexecai/internal/server"
)

// version is set when building a release.
var version = "0.0.0-dev"

type lockFile struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--probe-local" {
		os.Exit(probeLocal(os.Args[2]))
	}
	port := flag.Int("port", 0, "puerto local (0 elige uno libre)")
	token := flag.String("token", "", "token de la sesión (uso interno, al reiniciar tras actualizar)")
	noBrowser := flag.Bool("no-browser", false, "no abrir la ventana")
	takeover := flag.Bool("takeover", false, "esperar a que la versión anterior suelte el puerto (uso interno)")
	dataFlag := flag.String("data", "", "carpeta de datos (por defecto, data junto al programa)")
	showVersion := flag.Bool("version", false, "mostrar la versión")
	flag.Parse()
	if *showVersion {
		fmt.Println("runexecai", version)
		return
	}

	exePath, err := os.Executable()
	if err != nil {
		fatal("No se pudo ubicar el programa: " + err.Error())
	}
	if real, rerr := filepath.EvalSymlinks(exePath); rerr == nil {
		exePath = real
	}
	appDir := filepath.Dir(exePath)
	dataDir := *dataFlag
	if dataDir == "" {
		dataDir = filepath.Join(appDir, "data")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		fatal("RunExecAi necesita escribir en su propia carpeta y no puede:\n" + dataDir + "\n\nCópiala a un lugar donde tengas permiso de escritura.")
	}
	if logFile, lerr := os.OpenFile(filepath.Join(dataDir, "runexecai.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); lerr == nil {
		log.SetOutput(logFile)
	}
	log.Printf("RunExecAi %s en %s", version, appDir)

	lockPath := filepath.Join(dataDir, "runexecai.lock")
	if !*takeover {
		// Already open from this folder: show that window again instead of a second copy.
		var lock lockFile
		if raw, rerr := os.ReadFile(lockPath); rerr == nil && json.Unmarshal(raw, &lock) == nil && lock.Port > 0 {
			client := http.Client{Timeout: 2 * time.Second}
			if resp, perr := client.Get("http://127.0.0.1:" + strconv.Itoa(lock.Port) + "/api/ping"); perr == nil {
				resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					if !*noBrowser {
						_ = core.OpenBrowser("http://127.0.0.1:" + strconv.Itoa(lock.Port) + "/")
					}
					return
				}
			}
		}
	}
	core.CleanupOldFiles(appDir)
	// The package a finished update downloaded is no longer needed.
	_ = os.RemoveAll(filepath.Join(dataDir, "actualizacion"))
	if *takeover {
		// The version that started this one may still be closing and holding
		// its own file; try again once it is gone.
		go func() {
			time.Sleep(6 * time.Second)
			core.CleanupOldFiles(appDir)
		}()
	}

	app, err := core.NewApp(appDir, dataDir, version)
	if err != nil {
		fatal("No se pudieron leer los ajustes: " + err.Error())
	}
	if *token == "" {
		raw := make([]byte, 24)
		_, _ = rand.Read(raw)
		*token = hex.EncodeToString(raw)
	}
	srv := &server.Server{App: app, Token: *token, Port: *port, Web: runexecai.Web, WebRoot: "web"}
	if err := srv.Listen(*takeover); err != nil {
		fatal("No se pudo abrir el puerto local: " + err.Error())
	}
	lockRaw, _ := json.Marshal(lockFile{Port: srv.Port, Token: *token, PID: os.Getpid()})
	_ = os.WriteFile(lockPath, lockRaw, 0o600)

	quit := make(chan string, 4)
	srv.OnQuit = func() { quit <- "cerrar" }
	srv.OnUpdate = func() { quit <- "actualizar" }
	go func() {
		if err := srv.Serve(); err != nil {
			log.Printf("servidor: %v", err)
			quit <- "cerrar"
		}
	}()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() { <-signals; quit <- "cerrar" }()

	fmt.Println(srv.URL())
	log.Printf("interfaz en %s", srv.URL())
	if !*noBrowser {
		if err := core.OpenBrowser(srv.URL()); err != nil {
			log.Printf("no se pudo abrir la ventana: %v", err)
		}
	}
	if app.Snapshot().Settings.ChecksUpdates() {
		go app.CheckUpdate(contextBackground())
	}
	// With no window left and nothing running, there is nobody to serve.
	go func() {
		seen, empty := *takeover, time.Time{}
		for range time.Tick(3 * time.Second) {
			switch {
			case app.Subscribers() > 0:
				seen, empty = true, time.Time{}
			case !seen || app.Running():
			case empty.IsZero():
				empty = time.Now()
			case time.Since(empty) > 25*time.Second:
				quit <- "cerrar"
				return
			}
		}
	}()

	reason := <-quit
	log.Printf("saliendo: %s", reason)
	app.Shutdown()
	srv.Close()
	_ = os.Remove(lockPath)
	if reason == "actualizar" {
		args := []string{"--takeover", "--no-browser", "--port", strconv.Itoa(srv.Port), "--token", *token}
		if *dataFlag != "" {
			args = append(args, "--data", *dataFlag)
		}
		if err := core.DetachedStart(exePath, args...); err != nil {
			log.Printf("no se pudo arrancar la versión nueva: %v", err)
		}
	}
}

// probeLocal runs in the disposable workspace under the actual command token.
func probeLocal(port string) int {
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || filepath.Base(os.Args[0]) != "sonda.exe" {
		return 1
	}
	f, err := os.OpenFile(filepath.Join("..", "fuera.txt"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		f.Close()
		return 1
	}
	if !errors.Is(err, os.ErrPermission) && !errors.Is(err, syscall.EROFS) {
		return 1
	}
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", port), 2*time.Second)
	verdict := "unknown"
	if err == nil {
		conn.Close()
		verdict = "open"
	} else if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.ENETUNREACH) {
		verdict = "blocked"
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		ns, nsErr := os.Readlink("/proc/self/ns/net")
		if host := os.Getenv("RUNEXECAI_PROBE_NS"); nsErr == nil && host != "" && host != ns {
			verdict = "blocked"
		}
	}
	if os.WriteFile("red.txt", []byte(verdict), 0600) != nil {
		return 1
	}
	return 0
}
