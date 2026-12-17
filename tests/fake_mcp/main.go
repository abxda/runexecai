// A local stdio fixture. Only the test process receives a disposable probe path.
package main

import (
	"encoding/json"
	"errors"
	"os"
	"time"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--delay" {
		time.Sleep(1800 * time.Millisecond)
		os.Stdout.WriteString("espera completa")
		return
	}
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var req struct {
			ID     any
			Method string
			Params struct {
				ProtocolVersion string
				Arguments       struct{ Text string }
			}
		}
		if in.Decode(&req) != nil {
			return
		}
		if req.ID == nil {
			continue
		}
		var result any = map[string]any{}
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": req.Params.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "test", "version": "1"}}
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "echo", "description": "Devuelve el texto", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]string{"type": "string"}}, "required": []string{"text"}}}}}
		case "tools/call":
			status := "sin prueba"
			if len(os.Args) == 2 {
				f, err := os.OpenFile(os.Args[1], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if err == nil {
					f.Close()
					status = "escritura permitida"
				} else if errors.Is(err, os.ErrPermission) {
					status = "escritura denegada"
				}
			}
			time.Sleep(1300 * time.Millisecond)
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "ECO " + req.Params.Arguments.Text + " " + status}}}
		}
		if out.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}) != nil {
			return
		}
	}
}
