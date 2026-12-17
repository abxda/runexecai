package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ModelTest is the outcome of "Probar conexión".
type ModelTest struct {
	OK       bool     `json:"ok"`
	Error    string   `json:"error,omitempty"`
	URL      string   `json:"url"`
	Millis   int64    `json:"millis"`
	Models   []string `json:"models"`
	Window   int      `json:"window"`
	Selected string   `json:"selected"`
}

type modelList struct {
	Data []struct {
		ID          string `json:"id"`
		MaxModelLen int    `json:"max_model_len"`
		ContextLen  int    `json:"context_length"`
		ContextWin  int    `json:"context_window"`
	} `json:"data"`
}

func authHeader(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		key = "no-key"
	}
	return "Bearer " + key
}

// TestModel asks an OpenAI-compatible server for its models. It accepts the
// base address or the full /v1/models URL and reports the working base.
func TestModel(ctx context.Context, rawURL, key, wanted string) ModelTest {
	base := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if strings.HasSuffix(base, "/v1/models") {
		base = strings.TrimSuffix(base, "/models")
	}
	out := ModelTest{URL: base, Models: []string{}}
	if base == "" {
		out.Error = "Falta la dirección del servidor."
		return out
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	candidates := []string{base}
	if !strings.HasSuffix(base, "/v1") {
		candidates = append(candidates, base+"/v1")
	}
	var lastErr error
	for _, candidate := range candidates {
		start := time.Now()
		list, err := fetchModels(ctx, candidate, key)
		if err != nil {
			lastErr = err
			continue
		}
		out.OK = true
		out.URL = candidate
		out.Millis = time.Since(start).Milliseconds()
		for _, m := range list.Data {
			out.Models = append(out.Models, m.ID)
		}
		out.Selected = wanted
		found := false
		for _, m := range list.Data {
			if m.ID == wanted {
				found = true
			}
		}
		if !found && len(list.Data) > 0 {
			out.Selected = list.Data[0].ID
		}
		for _, m := range list.Data {
			if m.ID == out.Selected {
				out.Window = max(m.MaxModelLen, m.ContextLen, m.ContextWin)
			}
		}
		if len(list.Data) == 0 {
			out.OK = false
			out.Error = "El servidor respondió, pero no ofrece ningún modelo."
		}
		return out
	}
	out.Error = explainNetError(lastErr)
	return out
}

func fetchModels(ctx context.Context, base, key string) (modelList, error) {
	var list modelList
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return list, err
	}
	req.Header.Set("Authorization", authHeader(key))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return list, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return list, errors.New("el servidor pide una clave de acceso válida")
	}
	if resp.StatusCode != http.StatusOK {
		return list, fmt.Errorf("el servidor respondió con el código %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return list, errors.New("la respuesta no es la de un servidor de modelos compatible con OpenAI")
	}
	return list, nil
}

func explainNetError(err error) string {
	if err == nil {
		return "No se pudo conectar."
	}
	text := err.Error()
	switch {
	case strings.Contains(text, "context deadline exceeded") || strings.Contains(text, "Client.Timeout"):
		return "El servidor no respondió a tiempo. Revisa la dirección y que tu equipo esté en la misma red."
	case strings.Contains(text, "connection refused"):
		return "El equipo existe, pero nada responde en ese puerto. Revisa el número de puerto."
	case strings.Contains(text, "no such host"):
		return "No se encontró ese nombre de servidor. Revisa cómo está escrito."
	case strings.Contains(text, "no route to host") || strings.Contains(text, "network is unreachable"):
		return "Tu equipo no alcanza esa dirección. ¿Estás en la red de la organización?"
	}
	return "No se pudo conectar: " + text
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatUsage is what one direct request to the model cost.
type ChatUsage struct {
	Prompt     int `json:"prompt_tokens"`
	Completion int `json:"completion_tokens"`
	Total      int `json:"total_tokens"`
}

// Chat sends one request with no tools. RunExecAi uses it only to write session
// summaries; the agent's own work goes through the engine.
func Chat(ctx context.Context, set Settings, system, user string, maxTokens int) (string, ChatUsage, error) {
	var usage ChatUsage
	payload := map[string]any{
		"model": set.ModelName,
		"messages": []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		"max_tokens":  maxTokens,
		"temperature": 0.2,
		"stream":      false,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", usage, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(set.ModelURL, "/")+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", usage, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authHeader(set.APIKey))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", usage, errors.New(explainNetError(err))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return "", usage, fmt.Errorf("el modelo respondió con el código %d", resp.StatusCode)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage ChatUsage `json:"usage"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", usage, errors.New("no se entendió la respuesta del modelo")
	}
	if len(parsed.Choices) == 0 {
		return "", parsed.Usage, errors.New("el modelo no devolvió texto")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), parsed.Usage, nil
}
