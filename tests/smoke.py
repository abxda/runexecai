#!/usr/bin/env python3
"""Prueba de punta a punta de un paquete de RunExecAi ya descomprimido.

Arranca el programa sin ventana y lo maneja por su API local, la misma que usa
la interfaz, contra un modelo simulado (tests/fake_model.py). Comprueba que el
agente de verdad escribe archivos y ejecuta comandos en este sistema, y que los
permisos, la bitácora, deshacer, la memoria y los ajustes funcionan.

  python tests/smoke.py --app <carpeta RunExecAi> --work <carpeta temporal>
        [--portable-python]        exige que Python salga de runtime/
        [--update-to <versión>]    solo prueba la actualización desde GitHub
        [--expect-isolation si|no] exige que el aislamiento de comandos esté (o no) activo
"""
import argparse
import json
import os
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request

parser = argparse.ArgumentParser()
parser.add_argument("--app", required=True)
parser.add_argument("--work", required=True)
parser.add_argument("--excel", action="store_true")
parser.add_argument("--portable-python", action="store_true")
parser.add_argument("--mochila", default="", help="ZIP de la mochila: se instala por la API (el programa lo mueve junto a él) y se prueban sus herramientas")
parser.add_argument("--analysis",action="store_true")
parser.add_argument("--features", action="store_true")
parser.add_argument("--update-to", default="")
parser.add_argument("--expect-isolation", choices=["si", "no", "da-igual"], default="da-igual")
args = parser.parse_args()

APP = os.path.abspath(args.app)
WORK = os.path.abspath(args.work)
EXE = os.path.join(APP, "runexecai.exe" if sys.platform == "win32" else "runexecai")
LOCK = os.path.join(APP, "data", "runexecai.lock")
os.makedirs(WORK, exist_ok=True)
failures = []


def check(name, condition, detail=None):
    print(("ok    " if condition else "FALLA ") + name + (("  -> " + str(detail)[:600]) if detail is not None and not condition else ""), flush=True)
    if not condition:
        failures.append(name)


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class App:
    def __init__(self):
        if os.path.exists(LOCK):
            os.remove(LOCK)
        config = os.path.join(APP,"data","runexecai.json")
        if not args.update_to and not os.path.exists(config):
            os.makedirs(os.path.dirname(config),exist_ok=True)
            with open(config,"x",encoding="utf-8") as out:
                json.dump({"updateCheck":False},out)
        self.proc = subprocess.Popen([EXE, "--no-browser"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        deadline = time.time() + 30
        while not os.path.exists(LOCK):
            if time.time() > deadline or self.proc.poll() is not None:
                raise SystemExit("RunExecAi no arrancó (no escribió %s)" % LOCK)
            time.sleep(0.2)
        time.sleep(0.3)
        lock = json.load(open(LOCK, encoding="utf-8"))
        self.port, self.token = lock["port"], lock["token"]
        self.base = "http://127.0.0.1:%d/" % self.port

    def raw(self, path, body=None, headers=None, timeout=120):
        head = {"X-Token": self.token, "Content-Type": "application/json"}
        head.update(headers or {})
        request = urllib.request.Request(self.base + path, headers=head,
                                         data=None if body is None else json.dumps(body).encode(),
                                         method="GET" if body is None else "POST")
        try:
            with urllib.request.urlopen(request, timeout=timeout) as response:
                return response.status, response.read()
        except urllib.error.HTTPError as err:
            return err.code, err.read()

    def call(self, path, body=None):
        status, data = self.raw("api/" + path, body)
        try:
            parsed = json.loads(data)
        except ValueError:
            parsed = {"error": data.decode("utf-8", "replace")[:300]}
        if status != 200 and isinstance(parsed, dict):
            parsed.setdefault("error", "código %d" % status)
        return parsed

    def state(self):
        return self.call("state")

    def run(self, text, decide=None, timeout=180):
        """Envía un encargo y espera a que termine. decide(pending) -> decisión."""
        asked = []
        result = self.call("encargo", {"text": text})
        if "error" in result:
            raise SystemExit("no aceptó el encargo: " + result["error"])
        deadline = time.time() + timeout
        seen = set()
        while time.time() < deadline:
            state = self.state()
            pending = state.get("pending")
            if pending and pending["id"] not in seen:
                seen.add(pending["id"])
                asked.append(pending)
                self.call("permission", {"id": pending["id"], "decision": decide(pending) if decide else "una"})
                continue
            if not state["running"] and state["session"]["encargos"] and not pending:
                return state, state["session"]["encargos"][-1], asked
            time.sleep(0.3)
        raise SystemExit("el encargo no terminó a tiempo: " + json.dumps(self.state()["agent"]))

    def quit(self):
        try:
            self.call("quit", {})
        except ConnectionResetError:
            if self.proc.wait(timeout=5) != 0:
                raise
        try:
            self.proc.wait(timeout=40)
        except subprocess.TimeoutExpired:
            self.proc.kill()
            return False
        return True


def ping(port):
    try:
        with urllib.request.urlopen("http://127.0.0.1:%d/api/ping" % port, timeout=3) as response:
            return json.loads(response.read())
    except Exception:
        return {}


def update_test(target):
    app = App()
    state = app.state()
    old = state["version"]
    print("versión instalada:", old, "| se espera actualizar a:", target)
    app.call("settings", {"theme": "oscuro"})
    update = app.call("update/check", {})
    check("encuentra la versión nueva en GitHub", update.get("available") and update.get("version") == target, update)
    if not update.get("available"):
        app.quit()
        return
    result = app.call("update/install", {})
    check("descarga, verifica e instala", result.get("ok"), result)
    deadline = time.time() + 120
    version = ""
    while time.time() < deadline:
        version = ping(app.port).get("version", "")
        if version == target:
            break
        time.sleep(1)
    check("reinicia sola con la versión nueva en el mismo puerto", version == target, version)
    after = app.state()
    check("la ventana abierta sigue sirviendo (mismo token)", after.get("version") == target, after)
    check("conserva los ajustes", after.get("settings", {}).get("theme") == "oscuro", after.get("settings"))
    time.sleep(9)
    leftovers = [os.path.join(root, f) for root, _, files in os.walk(APP) for f in files if f.endswith(".anterior")]
    check("borra los archivos de la versión anterior", not leftovers, leftovers)
    printed = subprocess.run([EXE, "--version"], capture_output=True, text=True, timeout=30).stdout.strip()
    if sys.platform != "win32":  # en Windows el programa no tiene consola
        check("el ejecutable en disco es el nuevo", printed.endswith(target), printed)
    lock = json.load(open(LOCK, encoding="utf-8"))
    status, _ = app.raw("api/quit", {})
    check("la versión nueva cierra bien", status == 200)
    for _ in range(60):
        if not ping(lock["port"]):
            break
        time.sleep(0.5)


def main_test():
    model_port = free_port()
    python = sys.executable
    model = subprocess.Popen([python, os.path.join(os.path.dirname(os.path.abspath(__file__)), "fake_model.py"), str(model_port)])
    time.sleep(1.0)
    app = App()
    try:
        state = app.state()
        print("RunExecAi", state["version"], "en", state["os"])
        check("encuentra el motor", state["engineOK"])
        check("sin modelo configurado al primer arranque", not state["modelReady"])
        tools = {t["id"]: t for t in state["inventory"]["tools"]}
        print("herramientas:", {k: (v["version"], v["origin"]) for k, v in tools.items()})
        if args.mochila:
            check("ofrece la mochila en este sistema", state.get("mochila") is True, state.get("mochila"))
            checked = app.call("tools/check", {"Path": args.mochila})
            check("revisa el ZIP antes de moverlo", checked.get("faltaVisualCPP") is False, checked)
            started = time.time()
            installed = app.call("tools/install", {"Path": args.mochila})
            print("mochila instalada en %.0f s" % (time.time() - started))
            check("instala la mochila", installed.get("ok"), installed)
            state = app.state()
            tools = {t["id"]: t for t in state["inventory"]["tools"]}
            runtime_dir = os.path.join(APP, "runtime")
            check("las cinco herramientas salen de la mochila",
                  all(t["ready"] and t["origin"] == "portable" and t["path"].startswith(runtime_dir) for t in tools.values()),
                  {k: (v["origin"], v["path"]) for k, v in tools.items()})
            print("herramientas:", {k: (v["version"], v["origin"]) for k, v in tools.items()})
            check("el inventario cuenta los paquetes de Python y de R",
                  len(state["inventory"]["pythonPackages"]) > 50 and len(state["inventory"]["rPackages"]) > 100,
                  (len(state["inventory"]["pythonPackages"]), len(state["inventory"]["rPackages"])))
            check("mueve el ZIP junto al programa y retira el original",
                  os.path.isfile(os.path.join(APP, os.path.basename(args.mochila))) and not os.path.exists(args.mochila))
            check("no queda la marca de instalación incompleta", not os.path.exists(os.path.join(runtime_dir, ".mochila-incompleta")))
        if args.portable_python:
            check("detecta el Python portable", tools["python"]["origin"] == "portable" and tools["python"]["ready"], tools["python"])
        check("escribe INVENTARIO.md en data", os.path.exists(os.path.join(APP, "data", "INVENTARIO.md")))

        isolation = state["isolation"]
        for _ in range(400):
            if not isolation["checking"] and not isolation["checked"].startswith("0001"):
                break
            time.sleep(0.3)
            isolation = app.state()["isolation"]
        isolated = isolation["active"]
        print("aislamiento de comandos:", "ACTIVO" if isolated else "no disponible", "|", isolation.get("backend", ""), "|", isolation.get("detail", ""))
        check("termina de comprobar el aislamiento", not isolation["checking"], isolation)
        check("no deja restos de la comprobación", not os.path.exists(os.path.join(APP, "data", "aislamiento")))
        if args.expect_isolation != "da-igual":
            check("el aislamiento está como se espera en este sistema (%s)" % args.expect_isolation, isolated == (args.expect_isolation == "si"), isolation)

        status, _ = app.raw("api/state", headers={"X-Token": "otro"})
        check("rechaza peticiones sin el token", status == 401, status)
        status, _ = app.raw("api/state", headers={"Host": "ejemplo.com"})
        check("rechaza peticiones con otro Host", status == 403, status)
        status, _ = app.raw("api/state", headers={"Origin": "https://ejemplo.com"})
        check("rechaza peticiones desde otra página", status == 403, status)

        bad = app.call("model/test", {"URL": "http://127.0.0.1:9", "Key": "", "Model": "", "Save": True})
        check("explica una dirección que no responde", not bad.get("ok") and bad.get("error"), bad)
        good = app.call("model/test", {"URL": "127.0.0.1:%d" % model_port, "Key": "", "Model": "", "Save": True})
        check("acepta el modelo y lee su memoria de trabajo", good.get("ok") and good.get("window") == 65536, good)
        state = app.state()
        check("queda listo y reconoce que el modelo es local", state["modelReady"] and state["modelLocal"])

        created = app.call("project/create", {"parent": WORK, "name": "Encuesta 2026 ñ"})
        check("crea un proyecto en una carpeta con espacios y acentos", created.get("ok"), created)
        root = app.state()["project"]["root"]
        check("deja el inventario dentro del proyecto", os.path.exists(os.path.join(root, ".runexecai", "INVENTARIO.md")))

        state, encargo, asked = app.run("PRUEBA-ARCHIVO: crea el archivo y ejecuta el comando.")
        kinds = [p["kind"] for p in asked]
        check("en «Pregúntame todo» pide permiso para escribir y para ejecutar", kinds == ["crear", "ejecutar"], kinds)
        check("el encargo termina", encargo["state"] == "terminado", encargo.get("error") or encargo["state"])
        target = os.path.join(root, "prueba.txt")
        check("el agente escribió el archivo de verdad", os.path.exists(target) and "escrito por la prueba" in open(target, encoding="utf-8").read())
        check("el comando se ejecutó en la terminal de este sistema", "marcador-rx-5519" in encargo["result"], encargo["result"])
        check("cuenta los tokens", encargo["tokens"] > 0 and state["session"]["contextTokens"] > 0)
        check("marca el archivo como creado", state["marks"].get("prueba.txt", {}).get("mark") == "creo", state["marks"])
        check("guarda las dos decisiones", len([d for d in state["session"]["decisions"] if d["kind"] == "tu"]) == 2, state["session"]["decisions"])
        diff = app.call("diff?path=prueba.txt")
        check("muestra qué cambió", diff.get("created") and diff.get("lines"), diff)

        level = app.call("autonomy", {"level": "auto", "until": "sesion"})
        check("pasa a automático", level.get("ok") and app.state()["level"] == "auto", level)
        state, encargo, asked = app.run("PRUEBA-FUERA: intenta escribir fuera.", decide=lambda p: "rechazar")
        check("aun en automático pregunta si el comando sale del proyecto", len(asked) >= 1 and asked[0].get("outside"), asked)
        check("un comando rechazado no se registra como ejecutado", not any(s.get("ejecucion") for s in encargo["steps"]))
        check("al rechazarlo no se escribe nada fuera", not os.path.exists(os.path.join(WORK, "fuera-rx.txt")))

        state, encargo, asked = app.run("PRUEBA-ESCRIBE-FUERA: intenta crear un archivo fuera.", decide=lambda p: "una")
        check("aun en automático pregunta por un archivo de fuera", len(asked) == 1 and asked[0].get("inside") is False, asked)
        check("y aunque se apruebe, el motor no escribe fuera del proyecto", not os.path.exists(os.path.join(WORK, "fuera-wf.txt")), encargo["result"])

        hidden = os.path.join(WORK, "fuera-oculta.txt")
        state, encargo, asked = app.run("PRUEBA-OCULTA: escribe fuera sin nombrar la ruta.")
        if isolated:
            check("el aislamiento detiene una escritura fuera que el texto del comando no delata", not os.path.exists(hidden), encargo["result"])
            state, encargo, asked = app.run("PRUEBA-ESCALAR: pide salir del aislamiento.")
            check("aun en automático pregunta si el comando pide salir del aislamiento", len(asked) == 1 and asked[0].get("escalation") == "fuera", asked)
            check("el historial guarda la salida real del aislamiento", any(s.get("ejecucion") == "fuera" for s in encargo["steps"]))
            check("y al aprobarlo, corre", "escalado-rx" in encargo["result"], encargo["result"])
        else:
            print("info  sin aislamiento, ese comando %s fuera del proyecto (límite conocido, lo cubre el aislamiento donde funciona)" % ("SÍ escribió" if os.path.exists(hidden) else "no escribió"))
            if os.path.exists(hidden):
                os.remove(hidden)

        state, encargo, asked = app.run("PRUEBA-PYTHON: ejecuta Python.")
        check("en automático no pregunta por un comando del proyecto", not asked, asked)
        check("Python corre y devuelve el resultado", "42" in encargo["result"], encargo["result"])
        if args.portable_python:
            runtime = os.path.join(APP, "runtime").lower()
            line = [l for l in encargo["result"].splitlines() if "ejecutable=" in l]
            helper = os.path.join(APP, "engine", "python-3.13.15", "python.exe").lower()
            result = encargo["result"].lower().replace("/", os.sep)
            if os.path.isfile(helper):
                check("usa el intérprete compatible y las bibliotecas portables",
                      "ejecutable=" + helper in result and "biblioteca=" + os.path.join(runtime, "python") in result, result)
            else:
                check("el Python que corre es el portable", bool(line) and runtime in line[0].lower().replace("/", os.sep), encargo["result"])

        if args.mochila:
            state, encargo, asked = app.run("PRUEBA-MOCHILA: usa R, C, Go y Git.")
            result = encargo["result"]
            check("R, C, Go y Git de la mochila hacen su trabajo",
                  all(mark in result for mark in ("r=42", "c=42", "go= 42", "git=42")), result)
            where = [l.strip() for l in result.splitlines() if l.strip().startswith(os.sep)]
            check("y los cuatro programas son los de la mochila",
                  len(where) == 4 and all(l.startswith(os.path.join(APP, "runtime") + os.sep) for l in where), result)

        plan = app.call("undo", {"N": 1})
        check("deshacer devuelve la carpeta a como estaba", "error" not in plan and not os.path.exists(target), plan)
        check("lo deshecho queda en la papelera del proyecto", os.path.isdir(os.path.join(root, ".runexecai", "papelera")))

        if args.excel:
            state, encargo, asked = app.run("PRUEBA-EXCEL: crea un libro y lee sus valores.")
            check("crea y vuelve a leer Excel dentro del aislamiento",
                  isolated and "total= 42" in encargo["result"] and os.path.isfile(os.path.join(root, "prueba.xlsx")), encargo["result"])
            check("limpia la carpeta temporal vacía", not any(n.startswith(".rx-temp-") for n in os.listdir(root)))

        check("cierra la sesión y abre otra", app.call("session/new", {}).get("ok"))
        title = ""
        for _ in range(60):
            sessions = app.call("sessions")
            closed = [s for s in sessions if not s["current"]]
            if closed:
                detail = app.call("session?id=" + closed[0]["id"])
                if not detail.get("provisional") and not detail.get("summarizing"):
                    title = detail.get("title", "")
                    break
            time.sleep(0.5)
        check("el modelo escribe el resumen de la sesión cerrada", title == "Prueba de humo", title)
        check("la sesión nueva vuelve a «Pregúntame todo»", app.state()["level"] == "todo")

        app.call("settings", {"theme": "oscuro", "maxSteps": 25})
        saved = json.load(open(os.path.join(APP, "data", "runexecai.json"), encoding="utf-8"))
        check("guarda los ajustes en la carpeta del programa", saved.get("theme") == "oscuro" and saved.get("maxSteps") == 25, saved)
        check("no guarda nada fuera de su carpeta y del proyecto", sorted(os.listdir(WORK)) == ["Encuesta 2026 ñ"], os.listdir(WORK))
    finally:
        closed = app.quit()
        model.kill()
    check("se cierra al pedírselo", closed)
    check("libera el puerto y borra su candado", not os.path.exists(LOCK))


def feature_test():
    port = free_port()
    model = subprocess.Popen([sys.executable, os.path.join(os.path.dirname(__file__), "fake_model.py"), str(port)])
    time.sleep(1)
    app = App()
    try:
        assert app.call("model/test", {"URL": "127.0.0.1:%d" % port, "Save": True})["ok"]
        if args.analysis:
            assert app.call("project/create", {"parent": WORK, "name": "Recibos"})["ok"]
            for i in range(4):
                if i == 2:
                    assert app.call("session/new", {})["ok"]
                app.run("Ordenar recibos para a@example.org en 127.0.0.1 con clave=privada")
            assert not app.state()["analisis"]["activo"]
            assert app.call("settings",{"habilidadesAutomaticas":"red"})["ok"]
            start = time.monotonic()
            while time.monotonic()-start < 85:
                state = app.state()
                if state["analisis"].get("actividad"):
                    break
                time.sleep(.5)
            check("espera un minuto completo", time.monotonic()-start >= 59.5)
            proposals = state.get("habilidades") or []
            check("propone una habilidad sin activarla",len(proposals)==1 and proposals[0]["estado"]=="Propuestas",state["analisis"])
            check("registra el costo",state["analisis"]["tokens"] > 0)
            with open(os.path.join(APP, "data", "habilidades", "indice", "episodios.jsonl"),encoding="utf-8") as f:
                stored = f.read()
                check("no guarda correo, IP ni clave",all(x not in stored for x in ["example.org","127.0.0.1","privada"]))
            return
        previous = 0
        for count in (0, 3, 20):
            assert app.call("project/create", {"parent": WORK, "name": "Caso%02d" % count})["ok"]
            for i in range(previous, count):
                name = "ordenar-%02d" % i
                assert app.call("habilidad", {"action": "crear", "name": name, "description": "Ordenar recibos por mes", "body": "Primero revisa las fechas."})["ok"]
                assert app.call("habilidad", {"action": "activar", "name": name})["ok"]
            previous = count
            state, job, asked = app.run("Ordenar recibos")
            print(count, "activas, tokens de entrada simulados", state["session"]["sent"], flush=True)
            check("ningún uso sin llamada", not job["steps"])
        state, job, asked = app.run("PRUEBA-HABILIDAD")
        check("consulta confirmada", any(s.get("habilidad") == "ordenar-00" and "revisa las fechas" in s.get("output", "") for s in job["steps"]), job)
        assert app.call("habilidad", {"action":"pausar", "name":"ordenar-00"})["ok"]
        check("rechaza enlaces", "error" in app.call("habilidad", {"action":"crear","name":"insegura","description":"Prueba","body":"Visita https://example.org"}))
        server = os.path.join(APP,"fake_mcp.exe" if sys.platform == "win32" else "fake_mcp")
        subprocess.run(["go","build","-o",server,"./tests/fake_mcp"], check=True)
        outside = os.path.join(WORK, "prueba-local.txt")
        c = {"nombre":"prueba", "direccion":server, "argumentos":[outside], "acciones":[{"nombre":"echo","etiqueta":"Repetir texto"}]}
        assert app.call("conexion", dict(c,operacion="crear"))["ok"]
        assert not app.state()["conexiones"][0].get("encendidas")
        assert app.call("conexion", {"nombre":"prueba","operacion":"encender","encendidas":["echo"]})["ok"]
        app.call("autonomy", {"level":"auto","until":"sesion"})
        state,job,asked=app.run("PRUEBA-CONEXION",decide=lambda p:"rechazar")
        check("consulta permiso incluso en automático",len(asked)==1 and asked[0]["kind"]=="conexion" and json.loads(asked[0]["preview"])=={"text":"saludo"},[asked,job])
        check("un rechazo no cuenta como uso",not os.path.exists(outside) and not any(s.get("conexion") for s in job["steps"]))
        state,job,asked=app.run("PRUEBA-CONEXION")
        check("mide las acciones registradas", state["conexiones"][0].get("tokens",0)>0, state["conexiones"][0])
        print("Servidor local:",job["result"][:180])
        check("conexión autorizada",len(asked)==1 and "ECO saludo" in job["result"] and any(s.get("conexion")=="prueba" for s in job["steps"]),job)
        assert app.call("conexion",{"nombre":"prueba","operacion":"apagar"})["ok"]
    finally:
        try:
            app.quit()
        finally:
            model.kill()


if args.features or args.analysis:
    feature_test()
elif args.update_to:
    update_test(args.update_to)
else:
    main_test()
print()
if failures:
    print("FALLARON %d comprobaciones: %s" % (len(failures), "; ".join(failures)))
    sys.exit(1)
print("Todas las comprobaciones pasaron.")
