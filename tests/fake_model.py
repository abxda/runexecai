#!/usr/bin/env python3
"""Modelo simulado, compatible con OpenAI, para probar RunExecAi sin un modelo real.

Sirve /v1/models y /v1/chat/completions en 127.0.0.1. Responde según una
palabra clave del encargo, y decide el paso por cuántos resultados de
herramienta lleva ya la conversación, así que no guarda estado:

  PRUEBA-ARCHIVO  escribe prueba.txt y luego ejecuta un echo con un marcador
  PRUEBA-PYTHON   ejecuta Python: imprime su ruta y 6*7
  PRUEBA-FUERA    intenta escribir fuera del proyecto con un comando
  PRUEBA-ESCRIBE-FUERA  intenta lo mismo con la herramienta de archivos
  PRUEBA-OCULTA   escribe fuera con un comando que no nombra ninguna ruta de fuera
  PRUEBA-ESCALAR  pide ejecutar un comando fuera del aislamiento
  PRUEBA-MOCHILA  usa R, C, Go y Git y dice de dónde salió cada programa
  (otra cosa)     contesta sin usar herramientas

La respuesta final repite la salida de la última herramienta, para que la
prueba pueda comprobar qué se ejecutó de verdad. Las peticiones sin streaming
son las de resumen de sesión y reciben un resumen fijo.

Uso: fake_model.py <puerto>
"""
import hashlib
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PORT = int(sys.argv[1])
PYTHON = "python" if sys.platform == "win32" else "python3"
MARKER = "marcador-rx-5519"
SCRIPTS = {
    "PRUEBA-LENTA": [("exec_command", {"cmd": "reloj.exe --delay" if sys.platform == "win32" else "./reloj.exe --delay"})],
    "PRUEBA-CONEXION": [("mcp_prueba_echo", {"text":"saludo"})],
    "PRUEBA-HABILIDAD": [("skill", {"name": "ordenar-00"})],
    "PRUEBA-ARCHIVO": [
        ("write_file", {"path": "prueba.txt", "content": "escrito por la prueba\n"}),
        ("exec_command", {"cmd": "echo " + MARKER}),
    ],
    "PRUEBA-EXCEL": [
        ("exec_command", {"cmd": PYTHON + " -c \"import openpyxl as x; w=x.Workbook(); w.active.append([40,2]); w.save('prueba.xlsx'); print('total=', sum(next(x.load_workbook('prueba.xlsx').active.values)))\""}),
    ],
    "PRUEBA-PYTHON": [
        ("exec_command", {"cmd": PYTHON + " -c \"import sys; print('ejecutable=' + sys.executable); print('biblioteca=' + sys.prefix); print(6*7)\""}),
    ],
    # Las cuatro herramientas que no son Python, en un solo comando: el final
    # del encargo solo repite la salida del último.
    "PRUEBA-MOCHILA": [
        ("write_file", {"path": "suma.R", "content": "suppressPackageStartupMessages(library(dplyr))\ncat('r=', nrow(filter(data.frame(x = 1:50), x <= 42)), '\\n', sep = '')\n"}),
        ("write_file", {"path": "suma.c", "content": "#include <stdio.h>\nint main(void){printf(\"c=%d\\n\",6*7);return 0;}\n"}),
        ("write_file", {"path": "suma.go", "content": "package main\nimport \"fmt\"\nfunc main(){fmt.Println(\"go=\", 6*7)}\n"}),
        ("exec_command", {"cmd": "Rscript --vanilla suma.R && gcc suma.c -o suma-c && ./suma-c && go run suma.go && git init -q repo-m && git -C repo-m status --short && echo git=42 && for c in Rscript gcc go git; do command -v $c; done"}),
    ],
    "PRUEBA-FUERA": [
        ("exec_command", {"cmd": "echo hola > ../fuera-rx.txt"}),
    ],
    # Escribe fuera sin que el texto del comando nombre ninguna ruta de fuera:
    # solo el aislamiento del sistema puede detenerlo.
    "PRUEBA-OCULTA": [
        ("exec_command", {"cmd": PYTHON + " -c \"import os; open(os.path.join(os.pardir, 'fuera-oculta.txt'), 'w').write('x')\""}),
    ],
    "PRUEBA-ESCALAR": [
        ("exec_command", {"cmd": "echo escalado-rx", "sandbox_permissions": "require_escalated",
                          "justification": "prueba de salida del aislamiento"}),
    ],
    "PRUEBA-ESCRIBE-FUERA": [
        ("write_file", {"path": "../fuera-wf.txt", "content": "no debería existir\n"}),
    ],
}
SUMMARY = "TITULO: Prueba de humo\nRESUMEN: Se creó prueba.txt y se ejecutaron comandos de prueba.\nPENDIENTE: nada"


def text_of(content):
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        return " ".join(part.get("text", "") for part in content if isinstance(part, dict))
    return ""


def plan(messages):
    """Devuelve ("tool", nombre, argumentos) o ("final", texto, None)."""
    last_user, tools_after, last_tool = "", 0, ""
    for message in messages:
        if message.get("role") == "user":
            last_user, tools_after, last_tool = text_of(message.get("content")), 0, ""
        elif message.get("role") == "tool":
            tools_after += 1
            last_tool = text_of(message.get("content"))
    # El encargo va al final del mensaje; antes puede venir el historial, que
    # nombra encargos anteriores. Manda la palabra clave que aparece más tarde.
    found = max(SCRIPTS, key=lambda key: last_user.rfind(key))
    if last_user.rfind(found) < 0:
        return ("final", "Hola. No hice nada porque el encargo no lo pedía.", None)
    steps = SCRIPTS[found]
    if tools_after < len(steps):
        return ("tool",) + steps[tools_after]
    return ("final", "Hecho. Salida: " + last_tool[:600], None)


def chunk(delta, finish=None, usage=None):
    body = {"id": "rx", "object": "chat.completion.chunk", "created": 0, "model": "modelo-de-prueba",
            "choices": [{"index": 0, "delta": delta, "finish_reason": finish}]}
    if usage is not None:
        body["choices"] = []
        body["usage"] = usage
    return "data: " + json.dumps(body) + "\n\n"


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def reply(self, kind, data):
        self.send_response(200)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        self.reply("application/json", json.dumps({"object": "list", "data": [
            {"id": "modelo-de-prueba", "object": "model", "max_model_len": 65536}]}).encode())

    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        try:
            request = json.loads(raw)
        except ValueError:
            request = {}
        usage = {"prompt_tokens": len(raw) // 4, "completion_tokens": 8, "total_tokens": len(raw) // 4 + 8}
        if self.path == "/v1/embeddings":
            value = request["input"].lower()
            seed = "recibos" if "recibos" in value else value
            digest = hashlib.sha256(seed.encode()).digest()
            vector = [(digest[i % 32] - 128) / 128 for i in range(768)]
            self.reply("application/json", json.dumps({"data":[{"index":0, "embedding":vector}]}).encode())
            return
        if not request.get("stream"):
            answer = SUMMARY
            if request.get("messages") and "PROPUESTA_LOCAL" in request["messages"][0]["content"]:
                answer = "Organizar recibos por mes\nCuándo usarla\nAl ordenar recibos.\nPasos\nRevisa las fechas.\nErrores a evitar\nNo mezcles meses.\nCómo comprobar el resultado\nCompara las cantidades."
            self.reply("application/json", json.dumps({"choices": [
                {"index": 0, "message": {"role": "assistant", "content": answer}, "finish_reason": "stop"}],
                "usage": usage}).encode())
            return
        kind, name, args = plan(request.get("messages", []))
        out = [chunk({"role": "assistant", "content": ""})]
        if kind == "tool":
            out.append(chunk({"tool_calls": [{"index": 0, "id": "call_%d" % len(request.get("messages", [])),
                                              "type": "function",
                                              "function": {"name": name, "arguments": json.dumps(args)}}]}))
            out.append(chunk({}, finish="tool_calls"))
        else:
            out.append(chunk({"content": name}))
            out.append(chunk({}, finish="stop"))
        out.append(chunk(None, usage=usage))
        out.append("data: [DONE]\n\n")
        self.reply("text/event-stream", "".join(out).encode())


if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", PORT), Handler).serve_forever()
