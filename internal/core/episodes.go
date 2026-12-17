package core

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Vector [256]float32
type Embedder interface {
	Embed(context.Context, string) (Vector, error)
}
type httpEmbedder struct{ base, model, key string }

func normalize(v Vector) (Vector, error) {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 || math.IsInf(sum, 0) || math.IsNaN(sum) {
		return Vector{}, errors.New("vector vacío o inválido")
	}
	for i := range v {
		v[i] = float32(float64(v[i]) / math.Sqrt(sum))
	}
	return v, nil
}
func dot(a, b Vector) float64 {
	var total float64
	for i, x := range a {
		total += float64(x) * float64(b[i])
	}
	return total
}
func (h httpEmbedder) Embed(ctx context.Context, text string) (Vector, error) {
	raw, _ := json.Marshal(map[string]string{"input": "task: clustering | query: " + text, "model": h.model})
	base := strings.TrimRight(h.base, "/")
	if u, err := url.Parse(base); err == nil && u.Path == "" {
		base += "/v1"
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/embeddings", bytes.NewReader(raw))
	if err != nil {
		return Vector{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if h.key != "" {
		req.Header.Set("Authorization", authHeader(h.key))
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return Vector{}, err
	}
	defer resp.Body.Close()
	var out struct {
		Data []struct{ Embedding []float32 }
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || len(out.Data) != 1 || len(out.Data[0].Embedding) < 256 {
		return Vector{}, errors.New("el servidor no devolvió 256 dimensiones")
	}
	var v Vector
	copy(v[:], out.Data[0].Embedding)
	return normalize(v)
}

var personal = []*regexp.Regexp{
	regexp.MustCompile("(?i)-----BEGIN[^-]*PRIVATE KEY-----(?s:.*?)-----END[^-]*PRIVATE KEY-----"),
	regexp.MustCompile("(?i)(?:password|contraseña|clave|bearer|token|api[ _-]?key|secret|authorization)\\s*[:=]?\\s*[^\\n]+"),
	regexp.MustCompile("(?i)https?://\\S+|\\S+@\\S+|(?:[0-9]{1,3}\\.){3}[0-9]{1,3}|[0-9a-f:]*:[0-9a-f:]+:[0-9a-f:]*"),
	regexp.MustCompile("(?i)(?:sk-|ghp_|github_pat_|AKIA)\\S+|[a-z0-9_+/=-]{22,}|(?:[0-9][ -]?){7,}"),
}

func cleanEpisode(text, root, home string) string {
	for _, r := range []struct{ path, tag string }{{root, "<PROYECTO>"}, {home, "<CASA>"}} {
		if r.path == "" {
			continue
		}
		for _, p := range []string{r.path, strings.ReplaceAll(r.path, "\\", "/")} {
			text = regexp.MustCompile("(?i)"+regexp.QuoteMeta(p)).ReplaceAllString(text, r.tag)
		}
	}
	for _, re := range personal {
		text = re.ReplaceAllString(text, "<PRIVADO>")
	}
	return clip(strings.Join(strings.Fields(text), " "), 550)
}

type episode struct {
	ID, Session, Text string
	Weight            int
	V                 Vector `json:"-"`
}
type group struct {
	IDs    []int
	Center Vector `json:"-"`
	Weight int
}

func (g *group) update(all []episode) {
	var v Vector
	g.Weight = 0
	for _, i := range g.IDs {
		e := all[i]
		g.Weight += e.Weight
		for j, x := range e.V {
			v[j] += x
		}
	}
	g.Center, _ = normalize(v)
}
func cluster(all []episode, threshold float64) []group {
	var groups []group
	for i, e := range all {
		best, score := -1, threshold
		for j, g := range groups {
			if n := dot(e.V, g.Center); n >= score {
				best, score = j, n
			}
		}
		if best < 0 {
			best = len(groups)
			groups = append(groups, group{})
		}
		g := &groups[best]
		g.IDs = append(g.IDs, i)
		g.update(all)
	}
	for i := range groups {
		if i >= len(groups) {
			break
		}
		for j := i + 1; j < len(groups); {
			if dot(groups[i].Center, groups[j].Center) < threshold {
				j++
				continue
			}
			groups[i].IDs = append(groups[i].IDs, groups[j].IDs...)
			groups[i].update(all)
			groups = append(groups[:j], groups[j+1:]...)
		}
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Weight > groups[j].Weight })
	return groups
}
func signature(e *Encargo, root, home string) (string, int) {
	steps := []string{}
	weight := 1
	if e.State != "terminado" {
		weight += 2
	}
	for _, st := range e.Steps {
		if st == nil {
			continue
		}
		if st.State == "rechazado" || st.State == "fallo" {
			weight++
		}
		switch st.Kind {
		case "leer", "escribir", "cambiar":
			ext := strings.ToLower(filepath.Ext(st.Path))
			switch ext {
			case ".csv", ".xlsx", ".pdf", ".docx", ".txt", ".json", ".png", ".jpg":
			default:
				ext = ""
			}
			steps = append(steps, st.Kind+" "+ext)
		case "ejecutar":
			if st.Execution == "" {
				continue
			}
			action := "ejecutar"
			for _, tool := range []string{"python", "rscript", "git", "go", "gcc"} {
				if strings.HasPrefix(strings.ToLower(strings.TrimSpace(st.Cmd)), tool+" ") {
					action += " " + tool
					break
				}
			}
			steps = append(steps, action)
		}
		if len(steps) >= 12 {
			break
		}
	}
	return cleanEpisode(e.Text, root, home) + "\n" + strings.Join(steps, " → "), weight
}
func identifier(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))[:20] }
func collect(ctx context.Context, recent []RecentProject, known map[string]bool) []episode {
	home, _ := os.UserHomeDir()
	var result []episode
	for _, project := range recent {
		dir := filepath.Join(project.Path, metaDir, "sesiones")
		resolved, err := filepath.EvalSymlinks(dir)
		root, rootErr := filepath.EvalSymlinks(project.Path)
		if err != nil || rootErr != nil || !within(root, resolved) {
			continue
		}
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if ctx.Err() != nil {
				return nil
			}
			if !f.Type().IsRegular() || filepath.Ext(f.Name()) != ".json" {
				continue
			}
			info, err := f.Info()
			if err != nil || info.Size() > 16<<20 {
				continue
			}
			var session Session
			if readJSON(filepath.Join(dir, f.Name()), &session) != nil {
				continue
			}
			sid := identifier(project.Path + "|" + session.ID)
			for i, e := range session.Encargos {
				if e == nil || e.Ended == nil || e.Text == "" {
					continue
				}
				switch e.State {
				case "terminado", "detenido", "error", "deshecho":
				default:
					continue
				}
				id := identifier(fmt.Sprintf("%s|%d|%v", sid, e.N, e.Started.UnixNano()))
				if known[id] {
					continue
				}
				text, weight := signature(e, project.Path, home)
				if i > 0 && regexp.MustCompile("(?i)^(corrige|no era|otra vez|arregla|repite)").MatchString(text) {
					weight++
				}
				result = append(result, episode{ID: id, Session: sid, Text: text, Weight: weight})
				known[id] = true
			}
		}
	}
	return result
}
func loadIndex(dir string) ([]episode, error) {
	f, err := os.Open(filepath.Join(dir, "episodios.jsonl"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	v, err := os.Open(filepath.Join(dir, "vectores.bin"))
	if err != nil {
		return nil, err
	}
	defer v.Close()
	var all []episode
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e episode
		if json.Unmarshal(sc.Bytes(), &e) != nil || binary.Read(v, binary.LittleEndian, &e.V) != nil {
			return nil, errors.New("índice incompleto")
		}
		all = append(all, e)
	}
	return all, sc.Err()
}
func saveIndex(dir string, all []episode, groups []group) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	var lines, vec bytes.Buffer
	for _, e := range all {
		if err := json.NewEncoder(&lines).Encode(e); err != nil {
			return err
		}
		if err := binary.Write(&vec, binary.LittleEndian, e.V); err != nil {
			return err
		}
	}
	for _, out := range []struct {
		name string
		data []byte
	}{{"vectores.bin", vec.Bytes()}, {"episodios.jsonl", lines.Bytes()}} {
		path := filepath.Join(dir, out.name)
		if err := os.WriteFile(path+".tmp", out.data, 0600); err != nil {
			return err
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			return err
		}
	}
	return writeJSON(filepath.Join(dir, "grupos.json"), groups)
}
