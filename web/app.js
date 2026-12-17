'use strict';
// RunExecAi — interfaz. Todo lo que se ve sale del estado real que entrega el
// programa local (/api/state); aquí no hay datos de ejemplo.

const TOKEN = document.querySelector('meta[name=rx-token]').content;
const $ = (sel, root = document) => root.querySelector(sel);
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const num = (n) => String(Math.round(n || 0)).replace(/\B(?=(\d{3})+(?!\d))/g, ' ');
const hhmm = (t) => (t ? new Date(t).toLocaleTimeString('es-MX', { hour: '2-digit', minute: '2-digit', hour12: false }) : '');
const dia = (t) => new Date(t).toLocaleDateString('es-MX', { weekday: 'long', day: 'numeric', month: 'long' });
const diaCorto = (t) => new Date(t).toLocaleDateString('es-MX', { day: 'numeric', month: 'short' });
const plural = (n, uno, varios) => `${num(n)} ${n === 1 ? uno : varios}`;
const firstLine = (s) => String(s || '').split(/\r?\n/)[0];
const bytes = (n) => (n < 1024 ? `${n} B` : n < 1048576 ? `${Math.round(n / 1024)} KB` : `${(n / 1048576).toFixed(1)} MB`);

let S = null; // estado del programa
let memTimer = null;
const ui = {
  view: 'bitacora', shown: '', sel: '', treeMode: 'todo', closed: new Set(), openEnc: new Set(), openStep: new Set(),
  previews: {}, modal: null, form: null, formDirty: false, hist: 'todo', webAsk: false, testing: false, lost: false,
  mem: { q: '', list: null, sel: '', detail: null }, restarting: false, checking: false,
};

const svg = (d, cls = 'ic ic-s') => `<svg class="${cls}" viewBox="0 0 24 24" aria-hidden="true">${d}</svg>`;
const I = {
  lock: svg('<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>'),
  globe: svg('<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18"/>'),
  book: svg('<path d="M5 4h11a3 3 0 0 1 3 3v13H8a3 3 0 0 1-3-3z"/><path d="M5 17a3 3 0 0 1 3-3h11"/>'),
  clock: svg('<circle cx="12" cy="12" r="8"/><path d="M12 8v4l3 2"/>'),
  gauge: svg('<path d="M4 17a8 8 0 1 1 16 0"/><path d="M12 17l4-5"/>'),
  shield: svg('<path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6z"/><path d="M9 12l2 2 4-4"/>'),
  sliders: svg('<path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12"/><circle cx="16" cy="6" r="2"/><circle cx="10" cy="12" r="2"/><circle cx="18" cy="18" r="2"/>'),
  stop: svg('<rect x="7" y="7" width="10" height="10" rx="1.5"/>'),
  search: svg('<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.5-4.5"/>'),
  folder: svg('<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>'),
  down: svg('<path d="M6 9l6 6 6-6"/>'),
  right: svg('<path d="M9 6l6 6-6 6"/>'),
  check: svg('<path d="M5 12l5 5 9-10"/>'),
  undo: svg('<path d="M9 14L4 9l5-5"/><path d="M4 9h10a6 6 0 0 1 0 12h-3"/>'),
  term: svg('<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9l3 3-3 3M13 15h4"/>'),
  open: svg('<path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>'),
  eye: svg('<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>'),
  diff: svg('<path d="M12 4v8M8 8h8M8 18h8"/>'),
  bolt: svg('<path d="M13 3L5 14h6l-1 7 8-11h-6z"/>'),
  plus: svg('<path d="M12 5v14M5 12h14"/>'),
  arrow: svg('<path d="M5 12h14M13 6l6 6-6 6"/>'),
  x: svg('<path d="M6 6l12 12M18 6L6 18"/>'),
  file: svg('<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>'),
  grid: svg('<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>'),
  down2: svg('<path d="M12 4v11M7 11l5 5 5-5M5 20h14"/>'),
  warn: svg('<path d="M12 4l9 16H3z"/><path d="M12 10v4M12 17v.5"/>'),
  up: svg('<path d="M6 15l6-6 6 6"/>'),
};
const spinner = (size = 14) => `<svg width="${size}" height="${size}" viewBox="0 0 24 24" aria-hidden="true" style="flex:none"><circle cx="12" cy="12" r="9" fill="none" stroke="var(--line-2)" stroke-width="3"/><path class="spin" d="M12 3a9 9 0 0 1 9 9" fill="none" stroke="var(--accent)" stroke-width="3" stroke-linecap="round"/></svg>`;
const markIcon = (mark, now) => {
  const c = now ? 'var(--accent)' : 'var(--ink-3)';
  if (mark === 'creo') return `<svg width="10" height="10" viewBox="0 0 10 10" aria-label="creó" style="flex:none"><rect x="1" y="1" width="8" height="8" rx="1.5" fill="${c}"/></svg>`;
  if (mark === 'cambio') return `<svg width="10" height="10" viewBox="0 0 10 10" aria-label="cambió" style="flex:none"><rect x="1.5" y="1.5" width="7" height="7" rx="1.5" fill="none" stroke="${c}" stroke-width="1.4"/><path d="M1.5 8.5L8.5 1.5V7a1.5 1.5 0 0 1-1.5 1.5z" fill="${c}"/></svg>`;
  if (mark === 'leyo') return `<svg width="10" height="10" viewBox="0 0 10 10" aria-label="solo leyó" style="flex:none"><circle cx="5" cy="5" r="3.6" fill="none" stroke="${c}" stroke-width="1.4"/></svg>`;
  return '<span style="width:10px;flex:none"></span>';
};

// ---------- comunicación ----------

async function api(path, body) {
  const options = { headers: { 'X-Token': TOKEN } };
  if (body !== undefined) {
    options.method = 'POST';
    options.headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(body);
  }
  const response = await fetch('/api/' + path, options);
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error || 'No se pudo completar.');
  return data;
}

function toast(text) {
  const box = document.createElement('div');
  box.textContent = text;
  $('#toast').appendChild(box);
  setTimeout(() => box.remove(), 5200);
}

async function act(path, body = {}, okText) {
  try {
    const out = await api(path, body);
    if (okText) toast(okText);
    await refresh();
    return out;
  } catch (err) {
    toast(err.message);
    return null;
  }
}

let refreshing = false, again = false;
async function refresh() {
  if (refreshing) { again = true; return; }
  refreshing = true;
  try {
    S = await api('state');
    ui.lost = false;
    render();
    if (currentView() === 'memoria') { clearTimeout(memTimer); memTimer = setTimeout(loadMemory, 300); }
  } catch (err) {
    ui.lost = true;
  }
  refreshing = false;
  if (again) { again = false; refresh(); }
}

function listen() {
  const source = new EventSource('/api/events?t=' + encodeURIComponent(TOKEN));
  source.onmessage = () => refresh();
  source.onerror = () => { ui.lost = true; if (S) render(); };
}

// ---------- dibujo ----------

function patch(el, html) {
  if (!el || el.__html === html) return;
  const active = document.activeElement;
  const keep = active && active.id && el.contains(active) ? { id: active.id, a: active.selectionStart, b: active.selectionEnd } : null;
  const stick = el.dataset.stick !== undefined && el.scrollHeight - el.scrollTop - el.clientHeight < 80;
  el.innerHTML = html;
  el.__html = html;
  if (keep) {
    const again = document.getElementById(keep.id);
    if (again) { again.focus(); try { again.setSelectionRange(keep.a, keep.b); } catch (e) { /* no es texto */ } }
  }
  if (stick) el.scrollTop = el.scrollHeight;
}

function theme() {
  const set = S.settings;
  let name = set.theme;
  if (name === 'sistema') name = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'oscuro' : 'claro';
  const app = $('#app');
  app.className = `bt ${name} t-${set.textSize}${S.level === 'auto' && S.project ? ' auto' : ''}`;
  $('#modal').className = name;
}

function currentView() {
  if (!S.modelReady && ui.view !== 'ajustes') return 'setup';
  if (!S.project) return ui.view === 'ajustes' ? 'ajustes' : 'inicio';
  return ['bitacora', 'memoria', 'gasto', 'permisos', 'habilidades', 'ajustes'].includes(ui.view) ? ui.view : 'bitacora';
}

function render() {
  if (!S) return;
  theme();
  patch($('#top'), renderTop());
  const view = currentView();
  const root = $('#view');
  if (!S.project) ui.draft = null;
  if (ui.shown !== view) {
    if (S.project && $('#composer')) ui.draft = { project: S.project.root, text: $('#composer').value };
    root.dataset.view = view;
    delete root.dataset.side;
    root.innerHTML = skeleton(view);
    root.__html = null;
    ui.shown = view;
    if (view === 'memoria') loadMemory();
    const log = $('#log');
    if (log) {
      const box = $('#composer');
      if (ui.draft?.project === S.project.root) { box.value = ui.draft.text; grow(box); }
      setTimeout(() => { log.scrollTop = log.scrollHeight; }, 0);
    }
  }
  ({ setup: drawSetup, inicio: drawInicio, bitacora: drawBitacora, memoria: drawMemoria, gasto: drawGasto, permisos: drawPermisos, habilidades: drawSkills, ajustes: drawAjustes }[view])();
  patch($('#modal'), renderModal());
  tick();
}

function skeleton(view) {
  if (view === 'bitacora') {
    return `<div class="side-tabs"><button class="btn btn-s" data-a="side" data-side="left">${I.folder}Archivos</button><button class="btn btn-s" data-a="side" data-side="">Encargos</button><button class="btn btn-s" data-a="side" data-side="right">Resultados</button></div>
<aside class="left col" aria-label="Mapa de archivos"><div id="lh"></div><div id="tree" class="scroll grow"></div><div id="fsel"></div></aside>
<main class="center col"><div id="loghead"></div><div id="log" class="scroll grow" data-stick style="padding:0 24px 0 12px"></div><div id="queue"></div>
<div class="composer"><div class="card">
<div class="available muted" id="available"></div><textarea id="composer" aria-label="Nuevo encargo" rows="1"></textarea>
<div class="row"><span class="grow small muted">Enter para enviar · Mayús + Enter para otra línea</span>
<button class="btn btn-p" data-a="send"><span id="send-label"></span>${I.arrow}</button></div></div></div></main>
<aside class="right col" aria-label="Entregables"><div id="ent" class="scroll grow col"></div><div id="rules"></div></aside>`;
  }
  if (view === 'memoria') {
    return `<aside class="left col" style="flex-basis:360px"><div id="mh"></div><div id="mlist" class="scroll grow"></div></aside><div class="page"><div class="inner" id="mdetail"></div></div>`;
  }
  return `<div class="page"><div class="inner" id="pg"></div></div>`;
}

// ----- barra superior y panel de instrumentos -----

const LEVELS = {
  todo: { name: 'Pregúntame todo', line: 'Pide permiso para escribir archivos y para ejecutar.' },
  ejecutar: { name: 'Antes de ejecutar', line: 'Escribe en el proyecto solo; pide permiso para ejecutar.' },
  auto: { name: 'Automático', line: 'Escribe y ejecuta sin preguntar dentro del proyecto.' },
};

function modelChip() {
  const set = S.settings;
  if (!S.modelReady) return `<span class="chip amber">${I.warn}Sin modelo configurado</span>`;
  const web = S.web ? `<span class="chip amber" title="En esta sesión el agente puede buscar en internet. Cada consulta te pide permiso.">${I.globe}Búsqueda web encendida</span>` : '';
  if (S.modelLocal) return `<span class="chip" title="El modelo corre en un servidor de tu red. Lo que encargues no sale a internet.">${I.lock}Red interna · ${esc(set.modelName)}</span>${web}`;
  return `<span class="chip amber" title="El modelo está en un servidor fuera de tu red: lo que encargues y lo que el agente lea viaja hasta allí.">${I.globe}Servidor externo · ${esc(set.modelName)}</span>${web}`;
}

function levelText() {
  const i = S.isolation;
  if (i.checking) return 'Comprobando';
  if (!S.engineOK || !i.available) return 'No disponible';
  if (!i.active) return 'Sin aislamiento';
  return i.level === 'archivos-red' ? 'Archivos y red' : 'Solo archivos (red sin bloquear)';
}

function liveStep() {
  return S.running && S.session?.encargos.find(e => e.n === S.agent.encargo)?.steps.find(st => st.state === 'curso' && (st.ejecucion || st.habilidad || st.conexion));
}

function activity(st) {
  if (st?.habilidad) return 'Consultando: ' + st.habilidad;
  if (st?.conexion) return 'Usando: ' + st.conexion;
  if (st?.ejecucion) return st.ejecucion === 'fuera' ? 'Comando fuera del aislamiento' : 'Comando aislado';
  return '';
}

const enabledConnections = () => S.conexiones.filter(c => c.encendidas?.length);
function connectionStatus() {
  const list = enabledConnections();
  return list.length ? plural(list.length, 'encendida', 'encendidas') + (list.some(c => c.deRed) ? ' · incluye de red' : '') : 'Ninguna';
}
function statusStrip() {
  const st = liveStep();
  const item = (icon, name, value, live, action, warn) =>
    `<button class="status-item ${live ? 'using' : ''} ${warn ? 'caution' : ''}" data-a="${action}" aria-label="${esc(name + ': ' + (live || value))}">${icon}<span>${live ? esc(live) : `<b>${name}</b> · ${esc(value)}`}</span></button>`;
  return `<div class="status-strip" aria-live="polite">
    ${item(I.shield, 'Aislamiento', levelText() + (enabledConnections().some(c => !c.deRed) ? (S.isolation.active ? ' · conexión local con protección sin verificar' : ' · conexión local sin aislamiento') : ''), st?.ejecucion && activity(st), 'isopanel', st?.ejecucion === 'fuera' || !S.isolation.active)}
    ${item(I.book, 'Habilidades', activeSkills().length ? plural(activeSkills().length, 'disponible', 'disponibles') : 'Ninguna', S.analisis.activo ? 'Analizando tus encargos' + (S.analisis.local ? ' · servidor local iniciado' : '') : st?.habilidad && activity(st), 'skills')}${S.analisis.activo ? '<button class="btn btn-s" data-a="analysis" data-mode="">Pausar</button>' : ''}
    ${item(I.globe, 'Conexiones', connectionStatus(), st?.conexion && activity(st), 'connections', st?.deRed)}
  </div>${ui.isopanel ? `<div class="iso-panel">${isolationCard()}</div>` : ''}`;
}

function isolationControls() {
  const i = S.isolation;
  const choice = (value, label, reason) => `<button class="btn btn-s" data-a="isochange" data-value="${value}" ${S.running || i.checking || reason ? 'disabled' : ''} aria-pressed="${i.mode === value && !reason}">${i.mode === value && !reason ? '✓ ' : ''}${label}${reason ? ' · ' + reason : ''}</button>`;
  return `<div class="row iso-options">${choice('auto', 'Archivos y red', i.level === 'archivos-red' ? '' : 'falta comprobar el bloqueo de red')}
    ${choice('auto', 'Solo archivos', i.level === 'archivos' ? '' : i.available ? 'el motor protege también la red' : 'falta comprobar la escritura')}
    ${choice('off', 'Sin aislamiento', '')}</div><p class="small muted">${S.running ? 'Podrás cambiarlo cuando termine el encargo.' : 'Al cambiarlo se reiniciará el motor para el siguiente encargo.'}</p>`;
}

function usageSummary(e) {
  const commands = e.steps.filter(st => st.ejecucion);
  const outside = commands.filter(st => st.ejecucion === 'fuera').length;
  const skills = e.steps.filter(st => st.habilidad && st.state === 'hecho');
  const connections = e.steps.filter(st => st.conexion);
  const part = (key, text) => `<button class="btn btn-q btn-s" data-a="filterSteps" data-n="${e.n}" data-kind="${key}" aria-pressed="${ui.filter?.n === e.n && ui.filter.kind === key}">${text}</button>`;
  const items = [
    skills.length && part('habilidad', plural(skills.length,'habilidad consultada','habilidades consultadas')),
    connections.length && part('conexion', plural(connections.length,'uso de conexión','usos de conexión') + ' (' + connections.filter(st => st.deRed).length + ' de red)'),
    commands.length && part('ejecucion', plural(commands.length,'comando','comandos') + (outside ? ' · ' + outside + ' fuera del aislamiento' : commands.length === 1 ? ' aislado' : ', todos aislados'))
  ].filter(Boolean);
  return items.length ? `<div class="usage small">En este encargo ${items.join(' · ')}</div>` : '';
}

function isolationCard() {
  const iso = S.isolation;
  let body;
  if (iso.checking) body = `<div class="row">${spinner()}<span>Comprobando si funciona en este equipo…</span></div>`;
  else if (iso.active) body = `<p class="soft">${I.shield} La prueba pudo escribir dentro de su carpeta y recibió una denegación fuera. ${esc(iso.detail)} Si el agente pide salir del aislamiento, tendrás que aprobarlo aparte.</p>${iso.backend === 'windows-restricted-token' ? '<p>En las pruebas de Windows, Python, R y Git no pudieron arrancar con este nivel de protección.</p>' : ''}`;
  else if (iso.mode === 'off') body = `<div class="row"><span class="chip amber">${I.shield}Apagado por ti</span><span class="soft">${iso.available ? 'En este equipo funciona; puedes volver a encenderlo en Ajustes.' : 'Además, la comprobación dice que en este equipo no funciona.'}</span></div><p class="soft">Un comando que apruebes corre con tu cuenta y puede alcanzar lo mismo que tú.</p>`;
  else body = `<div class="row"><span class="chip amber">${I.shield}No disponible en este equipo</span></div><p class="soft">${esc(iso.detail || 'La comprobación no pasó.')}</p><p class="soft">Mientras tanto la protección es la que ves en pantalla: cada comando te pide permiso, las herramientas de archivos del agente no escriben fuera del proyecto, y si un comando nombra una ruta de fuera RunExecAi pregunta siempre. Un comando que apruebes corre con tu cuenta.</p>`;
  return `<div class="card sec"><div class="row"><h2>Aislamiento de comandos</h2><span class="small muted">La barrera del sistema operativo, además de tus permisos</span><span class="grow"></span><button class="btn btn-s" data-a="isocheck" ${iso.checking || S.running ? 'disabled' : ''}>Comprobar de nuevo</button></div>${body}${isolationControls()}</div>`;
}

function agentHead() {
  const a = S.agent, s = S.session;
  const e = s.encargos.find((x) => x.n === a.encargo);
  const running = S.running;
  const names = { conexion: 'Usando una conexión', habilidad: 'Consultando una habilidad', listo: 'Listo', preparando: 'Preparando', pensando: 'Pensando', respondiendo: 'Escribiendo la respuesta', leyendo: 'Leyendo', escribiendo: 'Escribiendo un archivo', ejecutando: 'Ejecutando', buscando: 'Buscando en internet', espera: 'Espera tu decisión', terminado: 'Terminado', detenido: 'Detenido', error: 'No pudo terminar' };
  let mark = `<span class="dot" style="width:8px;height:8px;border-radius:50%;background:var(--line-2);display:inline-block"></span>`;
  let color = 'var(--ink)';
  if (a.kind === 'espera') { mark = `<span class="pulse" style="width:10px;height:10px;border-radius:50%;background:var(--amber-bar);display:inline-block"></span>`; color = 'var(--amber)'; }
  else if (running) mark = spinner(14);
  else if (a.kind === 'terminado') { mark = `<span style="color:var(--green);display:inline-flex">${I.check}</span>`; }
  else if (a.kind === 'error') { mark = `<span style="color:var(--red);display:inline-flex">${I.warn}</span>`; color = 'var(--red)'; }
  if (S.busy) { mark = spinner(14); }
  const title = S.busy ? S.busy : names[a.kind] || a.kind;
  const timer = running || S.busy ? `<span style="font-weight:600;color:${a.kind === 'espera' ? 'var(--amber)' : 'var(--accent)'}" data-since="${esc(a.since)}"></span>` : '';
  let detail = '';
  if (running && a.detail && ['ejecutando', 'leyendo', 'escribiendo', 'espera', 'buscando'].includes(a.kind)) detail = `<div class="mono ell" style="color:var(--ink)">${esc(firstLine(a.detail))}</div>`;
  let sub = '';
  if (running && e) sub = `Encargo ${e.n} · paso ${e.steps.length || 1} · lleva <span data-mins="${esc(e.started)}"></span> en el encargo`;
  else if (a.kind === 'espera') sub = 'El agente está en pausa hasta que respondas';
  else if (a.kind === 'listo') sub = s.encargos.length ? 'Sin encargos en curso' : 'Escribe abajo tu primer encargo';
  else sub = a.detail || '';
  if (S.queue.length && running) sub += ` · ${plural(S.queue.length, 'encargo', 'encargos')} en cola`;
  return `<div class="row" style="gap:12px"><div class="col grow" style="gap:3px"><div class="row">${`<span style="display:inline-flex;width:16px;justify-content:center">${mark}</span>`}<span style="font-weight:600;font-size:14px;color:${color}">Ahora · <span aria-live="polite">${esc(activity(liveStep()) || title)}</span></span>${timer}</div>
<div style="padding-left:24px" class="col">${detail}<div class="small muted ell">${sub.includes('<span') ? sub : esc(sub)}</div></div></div>
<button class="btn" style="flex:none;height:36px" data-a="stop" ${running ? '' : 'disabled'}>${I.stop}Detener <span class="kbd">Esc</span></button></div>`;
}

function memoryInfo() {
  const used = S.session ? S.session.contextTokens : 0;
  const size = S.settings.contextWindow || 0;
  const pct = size ? Math.min(100, Math.round((used * 100) / size)) : 0;
  const tone = pct >= 90 ? 'red' : pct >= 75 ? 'amber' : 'accent';
  const color = tone === 'red' ? 'var(--red)' : tone === 'amber' ? 'var(--amber-bar)' : 'var(--accent)';
  return { used, size, pct, tone, color };
}

function memoryBar(m, h = 6) {
  return `<div class="bar" style="height:${h}px" role="img" aria-label="Memoria de trabajo al ${m.pct} por ciento"><span class="fill" style="width:${m.pct}%;background:${m.color}"></span><span class="mark" style="left:75%"></span><span class="mark" style="left:90%"></span></div>`;
}

function levelSeg() {
  return `<div class="seg" role="group" aria-label="Nivel de autonomía">${Object.keys(LEVELS).map((k) => `<button data-a="level" data-level="${k}" class="${S.level === k ? (k === 'auto' ? 'on-auto' : 'on') : ''}" aria-pressed="${S.level === k}">${k === 'auto' ? I.bolt : ''}${LEVELS[k].name}</button>`).join('')}</div>`;
}

function renderTop() {
  const p = S.project;
  const view = currentView();
  const tab = (id, icon, label) => `<button data-a="view" data-view="${id}" class="${view === id ? 'on' : ''}" ${view === id ? 'aria-current="page"' : ''}>${icon}${label}</button>`;
  const nav = p
    ? tab('bitacora', I.book, 'Bitácora') + tab('memoria', I.clock, 'Memoria') + tab('habilidades', I.book, 'Habilidades' + (library().some(s => s.estado === 'Propuestas') ? ' •' : '')) + tab('gasto', I.gauge, 'Gasto') + tab('permisos', I.shield, 'Permisos') + tab('ajustes', I.sliders, 'Ajustes')
    : (S.modelReady ? tab('inicio', I.grid, 'Proyectos') : '') + tab('ajustes', I.sliders, 'Ajustes');
  let html = `<header class="bar-top"><button class="brand" data-a="home" title="Ir a los proyectos"><img src="img/${$('#app').classList.contains('oscuro') ? 'logo-claro' : 'logo'}.svg" alt=""><span>Run<b>Exec</b><i>Ai</i></span></button>`;
  if (p) html += `<span class="vsep"></span><button class="row grow project-switch" data-a="home" title="Cambiar de proyecto · ${esc(p.root)}">${I.folder}<strong class="ell">${esc(p.name)}</strong>${I.down}</button>`;
  else html += '<span class="grow"></span>';
  html += `${modelChip()}<nav class="views" aria-label="Vistas">${nav}</nav></header>${statusStrip()}`;
  if (S.mochila && !S.inventory.runtimeDir && !ui.skipPack && (view === 'inicio' || view === 'setup')) {
    html += `<section class="pack"><img src="img/mochila.svg" alt="" width="54" height="54"><div class="grow"><strong>¿Tienes la mochila portable de desarrollo?</strong><p>Usa Python, R, Go, Git y C en este equipo sin instalarlos en ${S.os === 'windows' ? 'Windows' : 'el sistema'}. También puedes hacerlo después en Ajustes.</p></div>
<button class="btn btn-q" data-a="skipPack">Ahora no</button><button class="btn btn-p" data-a="choose" data-purpose="zip">Elegir ZIP…</button></section>`;
  }
  if (S.pending) html += `<div class="banner warn decision">${I.warn}<strong class="grow">La IA está en pausa hasta que decidas.</strong><button class="btn btn-s" data-a="review">Revisar solicitud</button></div>`;
  if (ui.lost) html += `<div class="banner warn">${I.warn}Se perdió la conexión con RunExecAi. Si cerraste el programa, vuelve a abrirlo.</div>`;
  if (!S.engineOK) html += `<div class="banner warn">${I.warn}Falta el motor (carpeta <span class="mono">engine</span>). Descomprime RunExecAi completo; así no puede trabajar.</div>`;
  const u = S.update;
  if (u.stage === 'descargando') html += `<div class="banner info">${spinner()}Descargando la versión ${esc(u.version)}… ${u.percent || 0} %</div>`;
  else if (u.stage === 'instalando' || u.stage === 'lista') html += `<div class="banner info">${spinner()}Instalando la versión ${esc(u.version)} y reiniciando…</div>`;
  else if (u.stage === 'error') html += `<div class="banner warn">${I.warn}No se pudo actualizar: ${esc(u.error)}<span class="grow"></span><button class="btn btn-s" data-a="update">Reintentar</button></div>`;
  else if (u.available) html += `<div class="banner info">${I.down2}Hay una versión nueva de RunExecAi: <strong>${esc(u.version)}</strong> (tienes la ${esc(S.version)}).<span class="grow"></span><a class="btn btn-s btn-q" href="${esc(u.page)}" target="_blank" rel="noopener">Qué trae</a><button class="btn btn-s btn-p" data-a="update" ${S.running ? 'disabled title="Espera a que termine el encargo"' : ''}>Descargar y reiniciar</button></div>`;
  if (p && S.level === 'auto') {
    const hasta = S.levelUntil === 'sesion' ? 'hasta que cierres esta sesión' : 'hasta que termine el encargo';
    html += `<div class="banner auto">${I.bolt}<span><strong>Automático en este proyecto.</strong> El agente escribe y ejecuta sin preguntarte dentro de ${esc(p.name)} · ${hasta}.</span><span class="grow"></span><button class="btn btn-s" data-a="level" data-level="todo">Volver a «Pregúntame todo»</button></div>`;
  }
  if (p && view !== 'ajustes') {
    const m = memoryInfo();
    const s = S.session;
    html += `<section class="panel" aria-label="Panel de instrumentos"><div>${agentHead()}</div>
<div style="flex:1 1 250px;gap:5px"><div class="row" style="justify-content:space-between;align-items:baseline"><span class="lbl">Memoria de trabajo</span><span>${m.pct >= 90 ? '<span class="small" style="color:var(--red);font-weight:600;margin-right:8px">Casi llena</span>' : ''}<strong style="font-size:15px">${m.size ? m.pct + ' %' : '—'}</strong></span></div>${memoryBar(m)}
<div class="small muted ell">${num(m.used)} de ${m.size ? num(m.size) : 'capacidad desconocida'} tokens</div></div>
<div style="flex:.75 1 190px;gap:3px"><span class="lbl">Gasto de la sesión</span><strong style="font-size:15px">${num(s.sent + s.received)} <span style="font-weight:500;font-size:12px" class="muted">tokens</span></strong><span class="small muted ell">en ${plural(s.encargos.length, 'encargo', 'encargos')} · <a href="#" data-a="view" data-view="gasto">Ver detalle</a></span></div>
<div>${levelSeg()}<div class="small muted ell">${LEVELS[S.level].line}</div></div></section>`;
  }
  return html;
}

// ----- bitácora -----

function stepLine(e, st) {
  const cmd = st.cmd ? `<span class="mono code">${esc(firstLine(st.cmd)).slice(0, 220)}</span>${st.cmd.includes('\n') ? ` <span class="muted small">+${st.cmd.split('\n').length - 1} líneas</span>` : ''}` : '';
  const path = st.path ? `<span class="mono code">${esc(st.path)}</span>` : '';
  const live = st.state === 'curso', wait = st.state === 'espera';
  let text = esc(st.title || st.tool);
  if (st.kind === 'leer') text = `${live ? 'Leyendo' : 'Leyó'} ${path || esc(st.title)}`;
  else if (st.kind === 'escribir') text = `${wait ? 'Quiere crear' : live ? 'Creando' : 'Creó'} ${path}`;
  else if (st.kind === 'cambiar') text = `${wait ? 'Quiere cambiar' : live ? 'Cambiando' : 'Cambió'} ${path}`;
  else if (st.kind === 'ejecutar') {
    const label = st.ejecucion ? (live ? 'Ejecutando un comando' : 'Ejecutó un comando') : wait ? 'Quiere ejecutar un comando' : st.state === 'rechazado' ? 'Comando rechazado' : live ? 'Preparando un comando' : 'Comando sin inicio confirmado';
    text = label + (st.ejecucion ? ` <span class="${st.ejecucion === 'fuera' ? 'caution' : 'soft'}">· ${st.ejecucion === 'fuera' ? 'fuera del aislamiento' : 'aislado · ' + (st.ejecucion === 'archivos-red' ? 'archivos y red' : 'solo archivos')}</span>` : '');
  }
  else if (st.kind === 'conexion') {
    const label = st.conexion ? (live ? 'Usando' : 'Usó') : st.state === 'rechazado' ? 'Rechazaste' : wait ? 'Quiere usar' : 'Solicitud para';
    text = `${I.globe} ${label} la conexión ${esc(st.conexion || st.path || '')}: ${esc(st.cmd || '')} <span class="${st.deRed ? 'caution' : 'soft'}">· ${st.deRed ? 'De red' : 'Local'}</span>`;
  }
  else if (st.kind === 'habilidad') text = `${I.book} ${live ? 'Consultando' : st.state === 'hecho' ? 'Consultó' : 'No pudo consultar'} la habilidad ${esc(st.habilidad || st.path)}`;
  else if (st.kind === 'web') text = `${wait ? 'Quiere buscar en internet' : live ? 'Buscando en internet' : 'Buscó en internet'}: «${esc(st.cmd)}»`;
  else if (st.kind === 'permiso') text = 'Pidió más acceso';
  const hows = { 'una vez': 'lo permitiste una vez', 'sesión': 'lo permitiste para esta sesión', 'sin preguntar': 'sin preguntar, por tu nivel de autonomía', regla: 'permitido por tu regla de esta sesión', rechazado: 'lo rechazaste' };
  let note = st.how && st.state !== 'espera' ? ` <span class="muted">· ${hows[st.how] || esc(st.how)}</span>` : '';
  if (!st.ejecucion && st.escalated === 'fuera') note += ' <span style="color:var(--amber)">· pidió salir del aislamiento</span>';
  else if (st.escalated === 'mas') note += ' <span style="color:var(--amber)">· con más acceso</span>';
  if (st.state === 'fallo' && st.title?.startsWith('Windows no pudo iniciar')) note += ` <span class="caution">${esc(st.title)}</span>`;
  if (st.state === 'fallo') note += ' <span style="color:var(--red)">· no salió bien</span>';
  let mk = `<span style="color:var(--green);display:inline-flex">${I.check}</span>`;
  if (live) mk = spinner(14);
  else if (wait) mk = `<span class="pulse" style="width:9px;height:9px;border-radius:50%;background:var(--amber-bar);display:inline-block;margin-top:3px"></span>`;
  else if (st.state === 'fallo') mk = `<span style="color:var(--red);display:inline-flex">${I.x}</span>`;
  else if (st.state === 'rechazado') mk = `<span style="color:var(--ink-3);display:inline-flex">${I.x}</span>`;
  const key = `${e.n}:${st.id}`;
  const has = (st.output || st.preview || st.cmd) && !wait;
  const open = ui.openStep.has(key);
  let extra = '';
  if (has && open) {
    if (st.cmd) extra += `<div class="pre mono">${esc(st.cmd)}</div>`;
    if (st.preview) extra += `<div class="pre mono">${esc(st.preview)}</div>`;
    if (st.conexion) extra += `<div class="small muted">Aprobaste este uso${st.ended ? ' · ' + ((Date.parse(st.ended)-Date.parse(st.started))/1000).toFixed(1) + ' s' : ''} · Respuesta de origen externo</div>`;
    if (st.output) extra += `<div class="pre mono">${esc(st.output)}</div>`;
  }
  const when = live ? `<strong style="color:var(--accent)" data-since="${esc(st.started)}"></strong>` : hhmm(st.ended || st.started);
  return `<li><span class="mk">${mk}</span><div class="grow col" style="gap:5px"><div class="row" style="align-items:flex-start"><${has ? `button class="what" data-a="step" data-key="${esc(key)}" title="Ver el detalle"` : 'span class="what"'} style="min-width:0;word-break:break-word">${text}${note}</${has ? 'button' : 'span'}><span class="grow"></span><span class="small muted" style="white-space:nowrap">${when}</span></div>${extra}</div></li>`;
}

function askPanel(p) {
  const root = S.project.root;
  const titles = { conexion: 'Quiere usar una conexión', ejecutar: p.escalation === 'fuera' ? 'Quiere ejecutar un comando fuera del aislamiento' : 'Va a ejecutar un comando', crear: 'Va a crear un archivo', cambiar: 'Va a cambiar un archivo', web: 'Quiere buscar en internet', otro: 'Pide permiso para algo más' };
  let body = '';
  if (p.kind === 'ejecutar') {
    body = `<div class="pre mono">${esc(p.cmd)}</div><div class="small muted">Se ejecuta en <span class="mono">${esc(root)}</span></div>`;
  } else if (p.kind === 'crear' || p.kind === 'cambiar') {
    body = `<div><span class="mono code">${esc(p.path)}</span></div>`;
    if (p.oldPreview) body += `<div class="small muted">Quita:</div><div class="pre mono">${esc(p.oldPreview)}</div><div class="small muted">Pone:</div>`;
    if (p.preview) body += `<div class="pre mono">${esc(p.preview)}</div>`;
  } else if (p.kind === 'web') {
    body = `<div class="pre mono">${esc(p.query)}</div>`;
  } else {
    body = `<div class="pre mono">${esc(p.preview || p.tool)}</div>`;
  }
  const facts = [];
  if (p.kind === 'conexion') {
    body = `<strong>${esc(p.path)} · ${esc(p.cmd)}</strong><p>Contenido que se enviaría</p><div class="pre mono">${esc(p.preview)}</div>`;
    facts.push(['Destino',p.deRed ? 'De red. Los datos saldrán del equipo.' : 'Programa local. Puede procesar los datos que le entregues.',p.deRed ? 'amber' : '']);
  }
  if (p.kind === 'crear' || p.kind === 'cambiar') {
    facts.push(p.inside ? ['Ubicación', 'Dentro de la carpeta del proyecto', ''] : ['Ubicación', 'Fuera de la carpeta del proyecto', 'amber']);
  }
  if (p.kind === 'ejecutar') {
    facts.push(p.outside ? ['Fuera del proyecto', 'El comando nombra rutas de fuera. Léelo con cuidado.', 'amber'] : ['Fuera del proyecto', 'No nombra rutas de fuera', '']);
    if (p.escalation === 'fuera') facts.push(['Aislamiento', 'Pide ejecutarlo FUERA del aislamiento: correría con tu cuenta, sin esa barrera.' + (p.reason ? ` Su motivo: «${p.reason}»` : ''), 'amber']);
    else if (p.escalation === 'mas') facts.push(['Aislamiento', 'Pide más acceso del que el aislamiento le da.' + (p.reason ? ` Su motivo: «${p.reason}»` : ''), 'amber']);
    else if (p.isolated) facts.push(['Aislamiento', 'Se usará el aislamiento comprobado. ' + S.isolation.detail, '']);
    else facts.push(['Alcance real', 'Sin aislamiento: puede modificar archivos fuera del proyecto con los permisos de tu cuenta.', 'amber']);
  }
  if (p.kind === 'web') facts.push(['Internet', 'Esta consulta sale de tu red hacia un buscador público.', 'amber']);
  const factsHtml = facts.length ? `<div class="facts">${facts.map(([k, v, tone]) => `<div><div class="lbl">${k}</div><div style="${tone ? 'color:var(--amber);font-weight:600' : ''}">${esc(v)}</div></div>`).join('')}</div>` : '';
  return `<div class="ask" role="group" aria-label="Espera tu decisión"><div class="row"><strong style="font-size:14px">${titles[p.kind] || titles.otro}</strong><span class="grow"></span><span class="chip amber">Espera tu decisión · <span data-since="${esc(p.since)}"></span></span></div>${body}${factsHtml}
<div class="opts"><button class="btn btn-p opt" data-a="decide" data-d="una"><span>Permitir esta vez <span class="kbd" style="color:inherit;border-color:currentColor">Enter</span></span><small>Solo esto, ahora</small></button>
${p.canSession ? `<button class="btn opt" data-a="decide" data-d="sesion"><span>Permitir en esta sesión</span><small>${esc(p.sessionLabel)}</small></button>` : ''}
<button class="btn opt" data-a="decide" data-d="rechazar"><span>Rechazar <span class="kbd">Esc</span></span><small>El agente no lo hace y busca otra salida</small></button></div></div>`;
}

function chips(e) {
  const out = [];
  for (const path of e.created) out.push(`<button class="chip" data-a="select" data-path="${esc(path)}">${markIcon('creo', true)}<span class="mono" style="font-size:11.5px">${esc(path)}</span></button>`);
  for (const path of e.changed) out.push(`<button class="chip" data-a="select" data-path="${esc(path)}">${markIcon('cambio', true)}<span class="mono" style="font-size:11.5px">${esc(path)}</span></button>`);
  for (const path of e.deleted) out.push(`<span class="chip">${I.x}<span class="mono" style="font-size:11.5px;text-decoration:line-through">${esc(path)}</span></span>`);
  if (e.commands) out.push(`<span class="chip">${I.term}${plural(e.commands, 'comando', 'comandos')}</span>`);
  return out.length ? `<div style="display:flex;flex-wrap:wrap;gap:6px">${out.join('')}</div>` : '';
}

function rich(text) {
  return esc(text).replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>').replace(/`([^`\n]+)`/g, '<span class="mono code">$1</span>');
}

function encCard(e) {
  const active = e.state === 'curso' || e.state === 'espera';
  const open = active || ui.openEnc.has(e.n);
  const tones = { terminado: ['green', I.check, 'terminado', 'var(--green)'], curso: ['accent', spinner(12), 'en curso', 'var(--accent)'], espera: ['amber', I.clock, 'espera tu decisión', 'var(--amber)'], error: ['red', I.warn, 'no pudo terminar', 'var(--red)'], detenido: ['', I.stop, 'detenido', 'var(--ink-3)'], deshecho: ['', I.undo, 'deshecho', 'var(--ink-3)'] };
  const [tone, icon, word, color] = tones[e.state] || tones.detenido;
  const when = active ? `desde ${hhmm(e.started)} · <span data-mins="${esc(e.started)}"></span>` : `${hhmm(e.started)} – ${hhmm(e.ended)}`;
  let body = `<p class="q">«${esc(e.text)}»</p>`;
  if (open && e.steps.length) body += `<ol class="steps">${e.steps.filter(st => ui.filter?.n !== e.n || st[ui.filter.kind]).map((st) => stepLine(e, st)).join('')}</ol>`;
  if (e.state === 'espera' && S.pending && S.pending.encargo === e.n) body += askPanel(S.pending);
  if (active && e.live) body += `<p class="res">${rich(e.live)}<span class="pulse">▍</span></p>`;
  if (!active && e.result) body += `<p class="res">${rich(e.result)}</p>`;
  if (e.error) body += `<p style="color:var(--red)">${esc(e.error)}</p>`;
  if (!active) body += chips(e) + usageSummary(e);
  const canUndo = !active && e.state !== 'deshecho' && e.checkpoint && !S.running;
  return `<div class="tl"><div class="time">${hhmm(e.started)}</div><div class="rail"><span class="badge ${tone}">${icon}</span><span class="line"></span></div><div class="body"><article class="card enc ${e.state}">
<div class="row" style="gap:10px"><span class="lbl" style="color:${color}">Encargo ${e.n} · ${word}</span><span class="small muted">${when}</span><span class="grow"></span><span class="small soft">${num(e.tokens)} tokens${active ? ' hasta ahora' : ''}</span>
${canUndo ? `<button class="btn btn-q btn-s" data-a="undo" data-n="${e.n}">${I.undo}Deshacer este encargo</button>` : ''}
${!active && e.steps.length ? `<button class="btn btn-q btn-s btn-i" style="width:26px" data-a="enc" data-n="${e.n}" aria-label="${open ? 'Ocultar' : 'Ver'} los pasos" title="${open ? 'Ocultar' : 'Ver'} los ${e.steps.length} pasos">${open ? I.up : I.down}</button>` : ''}</div>${body}</article></div></div>`;
}

const ideas = [
  [I.grid, 'Crear una página', 'Crea una página web para mi negocio. Antes de empezar, pregúntame qué ofrezco y qué estilo prefiero.'],
  [I.search, 'Explorar mis archivos', 'Revisa los archivos de esta carpeta y explícame qué contienen y para qué sirven, sin cambiar nada.'],
  [I.book, 'Planear una aplicación', 'Ayúdame a definir mi aplicación. Hazme una pregunta a la vez y después propón un plan sencillo, sin crear archivos todavía.'],
];

function drawBitacora() {
  const s = S.session;
  patch($('#loghead'), `<div class="row" style="padding:12px 24px 8px;gap:12px"><h1 style="font-size:16px;font-weight:600">Bitácora</h1><span class="small muted ell">Sesión del ${dia(s.started)} · empezó ${hhmm(s.started)}${s.resumedFrom ? ' · continúa una anterior' : ''}</span><span class="grow"></span>
<button class="btn btn-s" data-a="view" data-view="memoria">${I.clock}Sesiones anteriores</button></div>`);
  const items = [...s.encargos.map((e) => ({ t: e.started, e })), ...s.notes.map((n) => ({ t: n.time, n }))].sort((a, b) => new Date(a.t) - new Date(b.t));
  let log = items.map((it) => (it.e ? encCard(it.e) : `<div class="tl"><div class="time">${hhmm(it.t)}</div><div class="rail"><span style="width:9px;height:9px;border-radius:50%;background:var(--line-2);margin:6px 0"></span><span class="line"></span></div><div class="body"><div class="small muted" style="padding:6px 0 2px">${esc(it.n.text)}</div></div></div>`)).join('');
  if (!items.length) {
    log = `<section class="welcome"><div class="lbl">${s.carriedSummary ? 'Continuar sesión' : 'Paso 3 de 3 · Primer encargo'}</div><h2>¿Qué quieres lograr?</h2>
<p class="soft">Cuéntaselo a la IA o elige un ejemplo para editarlo antes de enviar.</p>
<div class="ideas">${ideas.map(([icon, title], i) => `<button class="card" data-a="idea" data-i="${i}">${icon}<strong class="grow">${title}</strong>${I.arrow}</button>`).join('')}</div>
<p class="muted small">Aquí verás cada paso y podrás deshacer los cambios en tus archivos.</p>
${s.carriedSummary ? `<div class="card sec"><div class="lbl">El agente parte de este resumen</div><p class="soft">${esc(s.carriedSummary)}</p></div>` : ''}</section>`;
  }
  patch($('#log'), log);
  patch($('#queue'), S.queue.length ? `<div style="padding:6px 24px 0;display:flex;flex-wrap:wrap;gap:6px;align-items:center"><span class="lbl">En cola</span>${S.queue.map((q, i) => `<span class="chip" title="${esc(q)}"><span class="ell" style="max-width:320px">${esc(q)}</span><button class="btn-q" style="border:0;background:none;cursor:pointer;display:inline-flex;padding:0" data-a="unqueue" data-i="${i}" aria-label="Quitar de la cola">${I.x}</button></span>`).join('')}</div>` : '');
  const box = $('#composer');
  $('#available').textContent = `Disponible para este encargo · ${levelText()} · ${availableSkills(box.value)} · Conexiones: ${enabledConnections().map(c=>c.nombre).join(', ') || 'ninguna'}`;
  box.placeholder = S.running ? 'El siguiente encargo empezará cuando termine el actual…' : 'Describe lo que necesitas con tus palabras…';
  $('#send-label').textContent = S.running ? 'Añadir a la cola' : 'Enviar encargo';
  if (S.pending && ui.lastPending !== S.pending.id) {
    ui.lastPending = S.pending.id;
    delete $('#view').dataset.side;
  }
  drawTree();
  drawEntregables();
}

function drawTree() {
  const marks = S.marks;
  const touched = new Set();
  if (ui.treeMode === 'tocados') for (const path of Object.keys(marks)) { const parts = path.split('/'); for (let i = 1; i <= parts.length; i++) touched.add(parts.slice(0, i).join('/')); }
  const rows = [];
  let hideBelow = null;
  for (const it of S.tree) {
    if (hideBelow && it.path.startsWith(hideBelow + '/')) continue;
    hideBelow = null;
    if (ui.treeMode === 'tocados' && !touched.has(it.path)) continue;
    const pad = 8 + it.depth * 16;
    if (it.dir) {
      const closed = ui.closed.has(it.path);
      if (closed) hideBelow = it.path;
      rows.push(`<li><button data-a="dir" data-path="${esc(it.path)}" style="padding-left:${pad}px"><span class="muted" style="display:inline-flex">${closed ? I.right : I.down}</span><span class="soft" style="display:inline-flex">${I.folder}</span><span class="ell" style="font-weight:600">${esc(it.name)}</span></button></li>`);
    } else {
      const m = marks[it.path];
      rows.push(`<li><button data-a="select" data-path="${esc(it.path)}" class="${ui.sel === it.path ? 'sel' : ''}" style="padding-left:${pad + 16}px">${markIcon(m && m.mark, m && m.now)}<span class="ell">${esc(it.name)}</span>${m ? `<span style="margin-left:auto;font-size:11px;white-space:nowrap" class="muted">${m.now ? 'enc. ' + m.encargo : 'antes'}</span>` : ''}</button></li>`);
    }
  }
  patch($('#lh'), `<div style="padding:14px 14px 10px;display:flex;flex-direction:column;gap:10px;border-bottom:1px solid var(--line)"><div class="row" style="justify-content:space-between"><h2 style="font-size:13px;font-weight:600">Mapa de archivos</h2><span style="font-size:11px" class="muted">solo lectura</span></div>
<div class="seg" role="group" aria-label="Qué mostrar"><button data-a="treemode" data-m="todo" class="${ui.treeMode === 'todo' ? 'on' : ''}">Todo el proyecto</button><button data-a="treemode" data-m="tocados" class="${ui.treeMode === 'tocados' ? 'on' : ''}">Lo que tocó el agente</button></div>
<div style="display:flex;flex-wrap:wrap;gap:4px 12px;font-size:12px" class="soft"><span class="row" style="gap:5px">${markIcon('creo', true)}creó</span><span class="row" style="gap:5px">${markIcon('cambio', true)}cambió</span><span class="row" style="gap:5px">${markIcon('leyo', true)}solo leyó</span><span class="muted">azul: esta sesión · gris: antes</span></div></div>`);
  patch($('#tree'), rows.length ? `<ul class="tree">${rows.join('')}</ul>` : `<div class="empty small">${ui.treeMode === 'tocados' ? 'El agente todavía no ha tocado ningún archivo.' : 'La carpeta está vacía. Copia aquí tus archivos o encarga algo.'}</div>`);
  drawSelected();
}

function drawSelected() {
  const el = $('#fsel');
  if (!el) return;
  const it = S.tree.find((x) => x.path === ui.sel && !x.dir);
  if (!it) { patch(el, ''); return; }
  const m = S.marks[it.path];
  const key = `${it.path}|${it.mod}`;
  const pv = ui.previews[key];
  if (pv === undefined) { ui.previews[key] = null; api('file?path=' + encodeURIComponent(it.path)).then((d) => { ui.previews[key] = d; render(); }).catch(() => { ui.previews[key] = { kind: 'otro' }; }); }
  let thumb = '';
  if (pv && pv.kind === 'imagen') thumb = `<div class="thumb" style="border:1px solid var(--line);border-radius:6px"><img src="/api/raw?path=${encodeURIComponent(it.path)}&t=${encodeURIComponent(TOKEN)}&v=${it.mod}" alt="Vista de ${esc(it.name)}"></div>`;
  else if (pv && pv.kind === 'texto') thumb = `<div class="pre mono" style="max-height:92px;overflow:hidden;font-size:11px">${esc(pv.text.split('\n').slice(0, 6).join('\n'))}</div>`;
  else if (pv && pv.kind === 'tabla') thumb = miniTable(pv, 3);
  const meta = [m ? (m.mark === 'creo' ? 'Creado' : m.mark === 'cambio' ? 'Cambiado' : 'Leído') + (m.now ? ` en el encargo ${m.encargo}` : ' en una sesión anterior') : 'Sin tocar por el agente', bytes(it.size)];
  if (pv && pv.kind === 'texto' && pv.lines) meta.push(plural(pv.lines, 'línea', 'líneas'));
  patch(el, `<div style="border-top:1px solid var(--line);padding:12px 14px 14px;display:flex;flex-direction:column;gap:8px">${thumb}<div><div class="mono" style="word-break:break-all">${esc(it.path)}</div><div class="small muted">${meta.join(' · ')}</div></div>
<div style="display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:6px"><button class="btn btn-s" data-a="preview" data-path="${esc(it.path)}">${I.eye}Vista previa</button><button class="btn btn-s" data-a="diff" data-path="${esc(it.path)}" ${m && m.now && m.mark !== 'leyo' ? '' : 'disabled title="El agente no lo ha cambiado en esta sesión"'}>${I.diff}Ver qué cambió</button></div>
<button class="btn btn-s" data-a="open" data-path="${esc(it.path)}">${I.open}Abrir con el programa del sistema</button><button class="btn btn-s btn-q" data-a="mention" data-path="${esc(it.path)}">${I.plus}Mencionar en el encargo</button></div>`);
}

function miniTable(pv, rows) {
  if (!pv.rows || !pv.rows.length) return '';
  const head = pv.rows[0].slice(0, 4), body = pv.rows.slice(1, 1 + rows);
  return `<table class="mini"><thead><tr>${head.map((c) => `<th>${esc(c)}</th>`).join('')}</tr></thead><tbody>${body.map((r) => `<tr>${r.slice(0, 4).map((c) => `<td>${esc(c)}</td>`).join('')}</tr>`).join('')}</tbody></table>`;
}

function drawEntregables() {
  const list = S.entregables;
  let html = `<div class="row" style="padding:14px 14px 4px"><h2 style="font-size:13px;font-weight:600">Resultados</h2><span class="chip" style="height:20px;font-size:11px">${list.length}</span><button class="btn btn-q btn-s" style="margin-left:auto" data-a="open" data-path=".">${I.folder}Abrir carpeta</button></div><div style="padding:8px 14px 14px;display:flex;flex-direction:column;gap:10px">`;
  if (!list.length) html += `<div class="card empty small" style="border-style:dashed">Las gráficas, tablas y reportes que produzca el agente aparecerán aquí.</div>`;
  for (const d of list) {
    let top = '';
    if (d.image) top = `<div class="thumb"><img src="/api/raw?path=${encodeURIComponent(d.path)}&t=${encodeURIComponent(TOKEN)}&v=${d.mod}" alt="${esc(d.name)}"></div>`;
    else if (d.kind === 'Tabla') {
      const key = `${d.path}|${d.mod}`;
      const pv = ui.previews[key];
      if (pv === undefined) { ui.previews[key] = null; api('file?path=' + encodeURIComponent(d.path)).then((x) => { ui.previews[key] = x; render(); }).catch(() => { ui.previews[key] = { kind: 'otro' }; }); }
      if (pv && pv.kind === 'tabla') top = `<div class="thumb" style="display:block;padding:8px 10px">${miniTable(pv, 3)}</div>`;
    }
    const key = `${d.path}|${d.mod}`;
    const pv = ui.previews[key];
    const sub = pv && pv.kind === 'tabla' && !pv.cut ? `${plural(pv.rowCount, 'fila', 'filas')} × ${pv.columns} columnas · ` : '';
    html += `<article class="card" style="overflow:hidden">${top}<div style="padding:10px 12px;display:flex;flex-direction:column;gap:6px"><div class="row" style="gap:6px">${I.file}<strong class="ell">${esc(d.name)}</strong><span class="chip" style="margin-left:auto;height:20px;font-size:11px;flex:none">${esc(d.kind)}</span></div>
<div class="small muted ell">${sub}<span class="mono">${esc(d.path)}</span> · encargo ${d.encargo}</div><div class="row" style="gap:6px"><button class="btn btn-s" data-a="open" data-path="${esc(d.path)}">${I.open}Abrir</button><button class="btn btn-q btn-s" data-a="reveal" data-path="${esc(d.path)}">Mostrar en la carpeta</button></div></div></article>`;
  }
  html += '</div>';
  patch($('#ent'), html);
  patch($('#rules'), `<section style="border-top:1px solid var(--line);padding:12px 14px 14px;display:flex;flex-direction:column;gap:8px;background:var(--panel)"><div class="row" style="justify-content:space-between"><span class="lbl">Permitido en esta sesión</span><a href="#" class="small" data-a="view" data-view="permisos">Ver todo</a></div>${rulesList(true)}</section>`);
}

function ruleText(r) {
  return r.type === 'cmd' ? `Ejecutar <span class="mono code">${esc(r.prefix)}</span> en el proyecto` : 'Crear y cambiar archivos del proyecto';
}

function rulesList(compact) {
  const rows = S.rules.map((r) => `<div class="row" style="gap:10px"><span class="soft" style="display:inline-flex">${r.type === 'cmd' ? I.term : I.folder}</span><div class="grow"><div>${ruleText(r)}</div><div class="small muted">lo permitiste a las ${hhmm(r.since)}</div></div><button class="btn btn-s" data-a="revoke" data-id="${esc(r.id)}">Retirar</button></div>`);
  if (S.level !== 'todo') rows.push(`<div class="row" style="gap:10px"><span class="soft" style="display:inline-flex">${I.folder}</span><div class="grow"><div>${S.level === 'auto' ? 'Escribir y ejecutar sin preguntar' : 'Escribir archivos del proyecto'}</div><div class="small muted">por el nivel «${LEVELS[S.level].name}»</div></div><button class="btn btn-s" data-a="level" data-level="todo">Cambiar</button></div>`);
  if (!rows.length) return `<div class="small muted">Nada por ahora. Con «Pregúntame todo», cada archivo y cada comando te piden permiso.</div>`;
  return rows.join('');
}

// ----- memoria -----

async function loadMemory() {
  try {
    ui.mem.list = await api('sessions?q=' + encodeURIComponent(ui.mem.q));
    if (!ui.mem.sel || !ui.mem.list.some((x) => x.id === ui.mem.sel)) ui.mem.sel = ui.mem.list.length ? ui.mem.list[0].id : '';
    ui.mem.detail = ui.mem.sel ? await api('session?id=' + encodeURIComponent(ui.mem.sel)) : null;
  } catch (err) { toast(err.message); }
  if (currentView() === 'memoria') drawMemoria();
}

function drawMemoria() {
  patch($('#mh'), `<div style="padding:14px;display:flex;flex-direction:column;gap:10px;border-bottom:1px solid var(--line)"><h1 style="font-size:16px;font-weight:600">Memoria</h1><p class="small muted">Cada sesión se guarda sola dentro de la carpeta del proyecto, con un resumen de lo logrado.</p>
<input id="memq" class="field" type="search" placeholder="Buscar en encargos, resultados y archivos…" value="${esc(ui.mem.q)}" data-f="memq"></div>`);
  const list = ui.mem.list;
  if (!list) { patch($('#mlist'), `<div class="empty">Cargando…</div>`); return; }
  patch($('#mlist'), list.length ? list.map((x) => `<button class="sess ${x.id === ui.mem.sel ? 'on' : ''}" data-a="mem" data-id="${esc(x.id)}"><span class="row small muted"><span>${dia(x.started)} · ${hhmm(x.started)}${x.ended ? ' – ' + hhmm(x.ended) : ''}</span><span class="grow"></span>${x.current ? '<span class="chip green" style="height:20px;font-size:11px">En curso</span>' : ''}</span><strong>${esc(x.title || 'Sesión sin encargos')}</strong><span class="small muted">${plural(x.encargos, 'encargo', 'encargos')} · ${num(x.tokens)} tokens</span>${x.match ? `<span class="small" style="color:var(--accent)">«…${esc(x.match)}»</span>` : ''}</button>`).join('') : `<div class="empty small">${ui.mem.q ? 'Ninguna sesión menciona eso.' : 'Todavía no hay sesiones guardadas.'}</div>`);
  const d = ui.mem.detail;
  if (!d) { patch($('#mdetail'), `<div class="empty">Elige una sesión para ver qué se hizo.</div>`); return; }
  const current = S.session && d.id === S.session.id;
  const files = Object.keys(d.files || {});
  const encs = (d.encargos || []).map((e) => `<tr><td class="muted" style="white-space:nowrap">${hhmm(e.started)}</td><td><strong>«${esc(e.text)}»</strong>${e.state === 'deshecho' ? ' <span class="chip" style="height:20px;font-size:11px">deshecho</span>' : ''}<div class="soft" style="margin-top:3px;white-space:pre-wrap">${rich(e.result || e.error || '')}</div></td><td class="num soft">${num(e.tokens)}</td></tr>`).join('');
  patch($('#mdetail'), `<div class="small muted">${dia(d.started)} · ${hhmm(d.started)}${d.ended ? ' – ' + hhmm(d.ended) + ' · cerrada' : ' · en curso'}</div><h1>${esc(d.title || 'Sesión sin encargos')}</h1>
<div class="row" style="flex-wrap:wrap;gap:6px"><span class="chip">${plural(d.encargos.length, 'encargo', 'encargos')}</span><span class="chip">${num(d.sent + d.received)} tokens</span><span class="chip">${plural(files.length, 'archivo tocado', 'archivos tocados')}</span></div>
<div class="card sec">${current
    ? `<h2>Esta es la sesión abierta</h2><p class="soft">Cuando cambies de tema o la memoria de trabajo se llene, ciérrala: queda guardada aquí con su resumen y empiezas otra limpia.</p><div><button class="btn" data-a="newsession" ${S.running || !d.encargos.length ? 'disabled' : ''}>Cerrar esta sesión y empezar otra</button></div>`
    : `<h2>Retomar donde la dejaste</h2><p class="soft">El agente lee este resumen y lo pendiente, y sigue desde ahí. La conversación completa se queda guardada para consultarla, sin llenar su memoria.</p><div><button class="btn btn-p" data-a="resume" data-id="${esc(d.id)}" ${S.running ? 'disabled' : ''}>Retomar esta sesión</button></div>`}</div>
<div class="card sec"><div class="row"><h2>Resumen de lo logrado</h2><span class="grow"></span>${d.summarizing ? `<span class="chip">${spinner(12)}El modelo lo está escribiendo…</span>` : d.provisional && !current ? `<span class="chip amber">Provisional: solo la lista de encargos</span><button class="btn btn-s" data-a="summarize" data-id="${esc(d.id)}">Escribir el resumen ahora</button>` : ''}</div><p class="soft" style="white-space:pre-wrap">${esc(d.summary || (current ? 'Se escribe al cerrar la sesión o al usar «Resumir y seguir».' : 'Sin resumen.'))}</p>${(d.pending || []).length ? `<h2>Quedó pendiente</h2><ul style="margin:0;padding-left:18px" class="soft">${d.pending.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>` : ''}</div>
<div class="card"><div class="sec" style="padding-bottom:8px"><h2>Encargos</h2></div>${encs ? `<table class="t"><tbody>${encs}</tbody></table>` : `<div class="empty small">Sin encargos.</div>`}</div>
${files.length ? `<div class="card sec"><h2>Archivos que tocó</h2><div style="display:flex;flex-wrap:wrap;gap:6px">${files.sort().map((f) => `<span class="chip">${markIcon(d.files[f].mark, current)}<span class="mono" style="font-size:11.5px">${esc(f)}</span></span>`).join('')}</div></div>` : ''}`);
}

// ----- gasto -----

function drawGasto() {
  const s = S.session, m = memoryInfo();
  const total = s.sent + s.received;
  const left = Math.max(0, m.size - m.used);
  let alert = '';
  const actions = `<div class="grid2"><button class="btn" style="height:auto;padding:10px 14px;flex-direction:column;align-items:flex-start;white-space:normal;text-align:left" data-a="compact" ${S.running || S.busy || !s.encargos.length ? 'disabled' : ''}><strong>Resumir y seguir</strong><span class="small muted" style="font-weight:400">Sigues aquí; la memoria de trabajo queda casi vacía. No se borra nada de la bitácora.</span></button>
<button class="btn" style="height:auto;padding:10px 14px;flex-direction:column;align-items:flex-start;white-space:normal;text-align:left" data-a="newsession" ${S.running || S.busy || !s.encargos.length ? 'disabled' : ''}><strong>Empezar una sesión nueva</strong><span class="small muted" style="font-weight:400">Esta se guarda en Memoria con su resumen.</span></button></div>`;
  if (m.size && m.pct >= 75) {
    alert = `<div class="card sec" style="border-color:${m.pct >= 90 ? 'var(--red-line)' : 'var(--amber-line)'};background:${m.pct >= 90 ? 'var(--red-soft)' : 'var(--amber-soft)'}"><h2 style="color:${m.pct >= 90 ? 'var(--red)' : 'var(--amber)'}">La memoria de trabajo está al ${m.pct} %</h2><p>Quedan unos ${num(left)} tokens${m.pct >= 90 ? ': alcanza para un encargo corto. Si se llena, el agente tendrá que parar a mitad de lo que esté haciendo.' : '. Conviene resumir antes de un encargo largo.'}</p>${actions}</div>`;
  }
  const max = Math.max(1, m.size || Math.max(...s.encargos.map((e) => e.contextEnd), 1));
  const fill = s.encargos.filter((e) => e.contextEnd).map((e) => `<div class="row small" style="gap:8px"><span class="muted" style="width:70px;flex:none">Encargo ${e.n}</span><div class="bar grow"><span class="fill" style="width:${Math.min(100, (e.contextEnd * 100) / max)}%"></span></div><span class="soft" style="width:74px;text-align:right;flex:none">${num(e.contextEnd)}</span></div>`).join('');
  const rows = s.encargos.map((e) => `<tr><td class="muted">${e.n}</td><td><strong>${esc(firstLine(e.text))}</strong><div class="small muted">${hhmm(e.started)} · ${plural(e.steps.length, 'paso', 'pasos')} · ${plural(e.requests, 'consulta al modelo', 'consultas al modelo')}</div></td><td class="num">${num(e.tokens)}</td><td class="num soft">${e.contextEnd ? `${num(e.contextEnd)}${m.size ? ` (${Math.round((e.contextEnd * 100) / m.size)} %)` : ''}` : '—'}</td></tr>`).join('');
  patch($('#pg'), `<div><h1>Gasto</h1><p>Habilidades · ${num(S.analisis.tokens)} tokens de propuestas en este equipo</p><p class="small muted">Sesión del ${dia(s.started)} · desde ${hhmm(s.started)} · ${plural(s.encargos.length, 'encargo', 'encargos')}</p></div>${alert}
<div class="grid2"><div class="card sec"><div class="row" style="justify-content:space-between;align-items:baseline"><span class="lbl">Memoria de trabajo</span><strong style="font-size:22px">${m.size ? m.pct + ' %' : '—'}</strong></div>${memoryBar(m, 10)}<div><strong>${num(m.used)}</strong> de ${m.size ? num(m.size) : 'tamaño desconocido'} tokens</div>
<p class="small muted">Es lo que el modelo tiene presente de esta conversación. Cada mensaje, archivo leído y resultado la llena un poco; resumir la vacía sin perder lo logrado.${m.size ? '' : ' Usa «Probar conexión» en Ajustes para saber cuánta ofrece tu servidor.'}</p>${fill ? `<div class="lbl" style="margin-top:4px">Cómo se llenó, encargo por encargo</div>${fill}` : ''}</div>
<div class="card sec"><div class="row" style="justify-content:space-between;align-items:baseline"><span class="lbl">Gasto de la sesión</span><strong style="font-size:22px">${num(total)}</strong></div><p class="small muted">Todo lo que el modelo leyó y escribió desde las ${hhmm(s.started)}, en tokens (trozos de texto de unas pocas letras). Crece más rápido que la memoria porque en cada paso vuelve a leer la conversación.</p>
<div class="row" style="gap:18px"><span>Leídos <strong>${num(s.sent)}</strong></span><span>Escritos <strong>${num(s.received)}</strong></span><span>Consultas <strong>${num(s.requests)}</strong></span></div></div></div>
${alert ? '' : `<div class="card sec"><h2>Cuando la memoria se llene</h2>${actions}</div>`}
<div class="card"><div class="sec" style="padding-bottom:8px"><h2>Por encargo</h2><p class="small muted">Los encargos largos o con muchos archivos leídos gastan más.</p></div>${rows ? `<table class="t"><thead><tr><th>#</th><th>Encargo</th><th style="text-align:right">Gasto (tokens)</th><th style="text-align:right">Memoria al terminar</th></tr></thead><tbody>${rows}<tr><td></td><td><strong>Total de la sesión</strong></td><td class="num"><strong>${num(total)}</strong></td><td class="num muted">${m.size ? 'tope: ' + num(m.size) : ''}</td></tr></tbody></table>` : `<div class="empty small">Todavía no hay encargos en esta sesión.</div>`}</div>`);
}

// ----- permisos -----

const library = () => (S.habilidades || []).slice().sort((a,b) => a.nombre < b.nombre ? -1 : 1);
const activeSkills = () => library().filter(s => s.estado === 'Activas');
function availableSkills(text) {
  const words = text.toLowerCase().split(/\s+/).filter(w => w.length > 2);
  const rank = s => words.filter(w => (s.nombre + ' ' + s.descripcion).toLowerCase().includes(w)).length;
  return activeSkills().sort((a,b) => rank(b)-rank(a)).slice(0,3).map(s => s.nombre).join(', ') || 'Sin habilidades';
}
function drawSkills() {
  const button = (name, action, label) => `<button class="btn btn-s" data-a="skill" data-name="${esc(name)}" data-action="${action}" ${S.running && action !== 'abrir' ? 'disabled' : ''}>${label}</button>`;
  const card = s => {
    const jobs = S.session.encargos.filter(e => e.steps.some(st => st.habilidad === s.nombre && st.state === 'hecho'));
    return `<article class="card sec"><div class="row"><strong class="grow">${esc(s.nombre)}</strong><span class="chip">${esc(s.origen)}</span><span class="chip amber">Sin verificar</span></div>
      <p>${esc(s.descripcion)}</p>${s.fallos >= 2 && s.estado === 'Activas' ? '<p class="caution">Los dos últimos encargos que la consultaron acabaron con error o se deshicieron. Considera pausarla.</p>' : ''}<div class="small muted">${num(s.usos)} usos · ${esc(s.ultima || 'Sin consultas')} · ≈${Math.ceil(new TextEncoder().encode('- Habilidad disponible mediante skill (' + s.nombre + '): ' + s.descripcion + '. No concede permisos.').length / 4)} tokens de descripción</div>
      ${jobs.map(e => `<button class="btn btn-q btn-s" data-a="usedSkill" data-n="${e.n}">Ver encargo ${e.n}</button>`).join('')}
      <details><summary>Instrucciones y origen</summary><div class="pre">${esc(s.texto)}</div>
      <strong>De dónde salió</strong><p>${esc(s.origen)} ${s.cantidad ? '· Has encargado ' + num(s.cantidad) + ' veces algo parecido.' : ''}</p>
      ${(s.ejemplos || []).map(t => `<p>${esc(t)}</p>`).join('')}
      <strong>Qué cambia si la activas</strong><p>La IA podrá consultar estas instrucciones en cualquier proyecto cuando le sean útiles.</p></details>
      <div class="row iso-options">${s.estado === 'Activas' ? button(s.nombre,'pausar','Pausar') : button(s.nombre,'activar','Activar')}
      ${s.estado === 'Propuestas' ? button(s.nombre,'despues','Ahora no') + button(s.nombre,'descartar','No volver a proponer') : ''}${button(s.nombre,'abrir','Abrir en este equipo')}${s.estado !== 'Archivadas' ? button(s.nombre,'archivar','Archivar') : ''}</div></article>`;
  };
  patch($('#pg'), `<h1>Habilidades</h1><p>Una habilidad guarda instrucciones para tareas que repites. Nunca concede permisos.</p>
    <p>Se guardan en este equipo, en data/habilidades. ${button('','carpeta','Abrir carpeta')}</p>
    <details class="card sec"><summary>Nueva habilidad</summary><label>Nombre corto<input id="sk-name" placeholder="ordenar-recibos" maxlength="48"></label><label>Para qué sirve<input id="sk-purpose" maxlength="150"></label><label>Instrucciones, hasta 400 palabras<textarea id="sk-body" rows="6"></textarea></label><button class="btn btn-p" data-a="createSkill" ${S.running?'disabled':''}>Guardar en Pausadas</button></details>
    ${['Activas','Propuestas','Pausadas','Archivadas'].map(state => `<h2>${state}</h2>${library().filter(s => s.estado === state).map(card).join('') || '<p class="small muted">Ninguna</p>'}`).join('')}
    <h2>Actividad</h2>${(S.analisis.actividad || []).map(a => `<p>${dia(a.fecha)} · ${hhmm(a.fecha)} · ${num(a.encargos)} encargos · ${num(a.segundos)} s · ${num(a.tokens)} tokens · ${esc(a.mensaje)}</p>`).join('') || '<p>Sin análisis registrados.</p>'}`);
}

function drawPermisos() {
  const s = S.session;
  const lvl = (k, title, text, w, x) => `<button class="lvl ${S.level === k ? 'on' : ''}" data-a="level" data-level="${k}" aria-pressed="${S.level === k}"><strong>${k === 'auto' ? I.bolt + ' ' : ''}${title}</strong><span class="soft small">${text}</span><span class="kv"><span class="muted">Escribir archivos</span><span>${w}</span></span><span class="kv"><span class="muted">Ejecutar comandos</span><span>${x}</span></span></button>`;
  const filters = { todo: () => true, tu: (d) => d.kind === 'tu' || d.kind === 'nivel', auto: (d) => d.kind === 'auto' || d.kind === 'regla', rechazo: (d) => d.kind === 'rechazo' };
  const all = [...s.decisions].reverse();
  const count = (k) => all.filter(filters[k]).length;
  const tone = { tu: '', auto: 'color:var(--accent)', regla: 'color:var(--accent)', rechazo: 'color:var(--red)', nivel: '' };
  const hist = all.filter(filters[ui.hist]).map((d) => `<tr><td class="muted" style="white-space:nowrap">${hhmm(d.time)}</td><td class="muted">${d.encargo || '—'}</td><td style="word-break:break-word">${esc(d.what)}</td><td><span style="${tone[d.kind] || ''};font-weight:500">${esc(d.answer)}</span>${d.detail ? `<div class="small muted">${esc(d.detail)}</div>` : ''}</td></tr>`).join('');
  const extra = S.settings.extraDirs.map((dir) => `<div class="row" style="gap:10px"><span class="soft" style="display:inline-flex">${I.folder}</span><div class="grow"><div>Escribir en <span class="mono code">${esc(dir)}</span></div><div class="small muted">carpeta adicional · siempre</div></div><button class="btn btn-s" data-a="view" data-view="ajustes">Ajustes</button></div>`).join('');
  const web = S.web ? `<div class="row" style="gap:10px"><span style="display:inline-flex;color:var(--amber)">${I.globe}</span><div class="grow"><div>Buscar en internet, con tu permiso en cada consulta</div><div class="small muted">solo esta sesión</div></div><button class="btn btn-s" data-a="web" data-on="false">Apagar</button></div>` : '';
  patch($('#pg'), `<div><h1>Permisos</h1><p class="small muted">Qué puede hacer el agente sin preguntarte, y todo lo que has decidido.</p></div>
<div class="card sec"><h2>Nivel de autonomía</h2><div class="grid2">${lvl('todo', 'Pregúntame todo', 'Te pide permiso antes de cada archivo y cada comando.', 'pregunta', 'pregunta')}${lvl('ejecutar', 'Pregunta antes de ejecutar', 'Escribe dentro del proyecto por su cuenta; los comandos te los consulta.', 'solo, dentro del proyecto', 'pregunta')}${lvl('auto', 'Automático en este proyecto', 'Trabaja sin preguntar. Tú eliges cuánto dura.', 'solo, dentro del proyecto', 'solo')}</div>
<p class="small muted">Puedes cambiarlo a mitad de un encargo: vale desde la siguiente acción. Cada sesión empieza en «${LEVELS[S.settings.autonomyDefault].name}» (se cambia en Ajustes).</p>
<p class="small ${S.isolation.active ? 'soft' : ''}" style="${S.isolation.active ? '' : 'color:var(--amber)'}">${S.isolation.active ? `${I.shield} El aislamiento limita la escritura al proyecto y a las carpetas adicionales permitidas. Salir requiere tu permiso en cualquier nivel.` : `${I.warn} El agente trabaja dentro de la carpeta del proyecto y sus herramientas de archivos no escriben fuera. Los comandos, en cambio, corren con tu cuenta y pueden alcanzar lo mismo que tú: por eso RunExecAi vuelve a preguntar, en cualquier nivel, cuando un comando nombra una ruta de fuera.`}</p></div>
${isolationCard()}
<div class="card sec"><div class="row"><h2>Vigentes</h2><span class="small muted">Lo que el agente puede hacer ahora sin preguntarte</span><span class="grow"></span>${S.rules.length ? `<button class="btn btn-s" data-a="revoke" data-id="todas">Retirar todos los de esta sesión</button>` : ''}</div>${rulesList(false)}${extra}${web}</div>
<div class="card"><div class="sec" style="padding-bottom:10px"><div class="row"><h2>Historial</h2><span class="small muted">Cada decisión, en orden</span><span class="grow"></span><div class="seg">${[['todo', 'Todo'], ['tu', 'Por ti'], ['auto', 'Sin preguntar'], ['rechazo', 'Rechazadas']].map(([k, n]) => `<button data-a="hist" data-k="${k}" class="${ui.hist === k ? 'on' : ''}">${n} · ${count(k)}</button>`).join('')}</div></div></div>
${hist ? `<table class="t"><thead><tr><th>Hora</th><th>Encargo</th><th>Qué pidió el agente</th><th>Qué se respondió</th></tr></thead><tbody>${hist}</tbody></table>` : `<div class="empty small">Sin decisiones todavía.</div>`}</div>`);
}

// ----- ajustes, primer arranque e inicio -----

function form() {
  if (!ui.form || !ui.formDirty) ui.form = { modelURL: S.settings.modelURL, modelName: S.settings.modelName, apiKey: '' };
  return ui.form;
}

function modelFields(first) {
  const f = form();
  const check = S.modelCheck || {};
  const models = check.ok && check.models.length ? check.models : (f.modelName ? [f.modelName] : []);
  let result = '';
  if (ui.testing) result = `<div class="row small">${spinner()}Probando…</div>`;
  else if (check.ok) result = `<div class="row small" style="color:var(--green)">${I.check}Responde en ${check.millis < 1 ? 'menos de 1' : check.millis} ms · ofrece ${check.window ? num(check.window) + ' tokens de memoria de trabajo' : 'una memoria de trabajo que no declara'}</div>`;
  else if (check.error) result = `<div class="row small" style="color:var(--red);align-items:flex-start">${I.warn}<span>${esc(check.error)}</span></div>`;
  return `<div class="setrow"><div><label for="f-url"><strong>Dirección del servidor</strong></label><div class="help">Pega la dirección que te dieron para la IA. Puede terminar en /v1 o /v1/models.</div></div><div><input id="f-url" class="field mono" data-f="modelURL" value="${esc(f.modelURL)}" placeholder="http://servidor:puerto/v1" spellcheck="false" autocomplete="off"></div></div>
<div class="setrow"><div><label for="f-key"><strong>Clave de acceso</strong></label><div class="help">Solo si el servidor la pide. Se guarda en la carpeta de RunExecAi, sin cifrar.</div></div><div><input id="f-key" class="field mono" type="password" data-f="apiKey" value="${esc(f.apiKey)}" placeholder="${S.hasKey ? 'Guardada. Escribe otra para cambiarla' : 'Opcional'}" autocomplete="off"></div></div>
<div class="setrow"><div><strong>Probar conexión</strong><div class="help">Comprueba que el servidor responde, qué modelos ofrece y cuánta memoria de trabajo da. Al responder, se guarda.</div></div><div class="col" style="gap:8px"><div><button class="btn ${first ? 'btn-p' : ''}" data-a="testmodel" ${ui.testing ? 'disabled' : ''}>${first ? 'Probar y guardar' : 'Probar conexión'}</button></div>${result}</div></div>
${models.length ? `<div class="setrow"><div><label for="f-model"><strong>Modelo</strong></label><div class="help">El servidor puede ofrecer varios; este es el que usa el agente.</div></div><div><select id="f-model" class="field" data-f="modelName">${models.map((m) => `<option ${m === S.settings.modelName ? 'selected' : ''}>${esc(m)}</option>`).join('')}</select></div></div>` : ''}`;
}

function toolsList() {
  return S.inventory.tools.map((t) => `<div class="row" style="padding:6px 0;border-top:1px solid var(--line)"><strong style="width:130px;flex:none">${esc(t.name)}</strong><span class="mono soft">${esc(t.version || '—')}</span><span class="small muted ell grow">${t.origin === 'portable' ? 'portable' : t.origin === 'sistema' ? 'instalada en este equipo' : ''}</span>${t.ready ? `<span class="chip green" style="height:20px;font-size:11px">Lista</span>` : `<span class="chip" style="height:20px;font-size:11px">${t.path ? 'No responde' : 'No está'}</span>`}</div>`).join('');
}

function hero(label, title, text) {
  return `<section class="hero"><div><span class="lbl">${label}</span><h1>${title}</h1><p>${text}</p></div>
<svg viewBox="0 0 240 150" aria-hidden="true">
<g transform="rotate(-9 120 75)"><path fill="#536ef5" d="M42 122V38q0-10 10-10h42l14 14h78q10 0 10 10v70z"/>
<rect x="66" y="22" width="113" height="96" rx="8" fill="#b8cdfd" transform="rotate(13 123 70)"/>
<rect x="59" y="30" width="113" height="96" rx="8" fill="white" transform="rotate(4 115 78)"/>
<path stroke="#92aefa" stroke-width="5" stroke-linecap="round" d="M77 46h38m-39 11 73 2"/>
<path d="M42 121 54 77q2-8 12-8h138q9 0 6 10l-13 43q-2 8-12 8H50q-10 0-8-9" fill="#84aafa"/>
<path d="m100 88 14 11-14 11m20 0h14" fill="none" stroke="white" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/></g>
<path fill="#75efda" d="M197 5q2 20 22 22-20 2-22 22-2-20-22-22 20-2 22-22M29 61q1 12 13 13-12 1-13 13-1-12-13-13 12-1 13-13"/></svg></section>`;
}

function drawSetup() {
  patch($('#pg'), `${hero('Paso 1 de 3 · Conexión', 'Conecta tu IA', 'Después elegirás una carpeta y podrás pedir tu primer trabajo sin escribir código.')}
<div class="card sec"><h2>¿Dónde está tu modelo?</h2>${modelFields(true)}
<p class="small soft">${I.lock} El servidor recibirá tus encargos y el contenido de los archivos que lea la IA. Usa uno de confianza.</p></div>`);
}

function drawInicio() {
  const recent = S.settings.recent;
  const cards = recent.map((r) => `<article class="card proj"><span class="badge" style="width:36px;height:36px;border-radius:8px">${svg('<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>', 'ic')}</span><div class="grow col" style="gap:2px"><strong class="ell">${esc(r.name)}</strong><span class="mono muted ell">${esc(r.path)}</span><span class="small soft ell">${diaCorto(r.lastUsed)}${r.lastEncargo ? ` · «${esc(firstLine(r.lastEncargo))}»` : ''}</span><span class="small muted">${plural(r.sessions, 'sesión', 'sesiones')} · ${plural(r.entregables, 'entregable', 'entregables')}</span></div><div class="col" style="gap:6px"><button class="btn btn-p" data-a="openproject" data-path="${esc(r.path)}">Abrir</button><button class="btn btn-q btn-s" data-a="forget" data-path="${esc(r.path)}" title="Solo la quita de esta lista; la carpeta no se toca">Quitar de la lista</button></div></article>`).join('');
  const set = S.settings;
  patch($('#pg'), `${hero(recent.length ? 'Proyectos' : 'Paso 2 de 3 · Proyecto', '¿En qué vamos a trabajar?', 'Cada proyecto es una carpeta. Allí se guardan tus archivos y el historial de lo que haces con la IA.')}
<div class="projects"><div class="col" style="gap:14px">
<div class="grid2"><button class="card proj" data-a="choose" data-purpose="create"><span class="tile">${I.plus}</span><span class="col"><strong>Nuevo proyecto</strong><span class="muted">Crea una carpeta vacía para empezar desde cero.</span></span>${I.arrow}</button>
<button class="card proj" data-a="choose" data-purpose="open"><span class="tile">${I.folder}</span><span class="col"><strong>Abrir carpeta</strong><span class="muted">Trabaja con archivos que ya tienes en tu equipo.</span></span>${I.arrow}</button></div>
<div class="lbl" style="margin-top:6px">Recientes</div>${cards || `<div class="card empty">Todavía no has abierto ningún proyecto.</div>`}</div>
<div class="col" style="gap:14px">
<div class="card sec"><div class="row">${I.sliders}<h2 class="grow">Tu modelo de IA</h2><button class="btn btn-s" data-a="view" data-view="ajustes">Cambiar</button></div><strong>${esc(set.modelName)}</strong><p class="small muted">Tus encargos y los archivos que lea la IA se envían a ${esc(set.modelURL)}.</p></div>
<div class="card sec"><div class="row">${I.shield}<h2 class="grow">Protección</h2>${S.isolation.checking ? `<span class="chip">${spinner(12)}Comprobando</span>` : S.isolation.active ? `<span class="chip green">Comandos aislados</span>` : `<span class="chip amber">Sin aislamiento</span>`}</div><p class="soft">Con «Pregúntame todo», la IA pide permiso antes de modificar archivos o ejecutar comandos.</p><p class="small muted">${S.isolation.checking ? 'Estamos comprobando si el sistema puede limitar los comandos a tu carpeta.' : S.isolation.active ? 'La prueba de escritura pasó. ' + esc(S.isolation.detail) : 'Los comandos aprobados pueden modificar archivos fuera del proyecto. Si no entiendes una solicitud, recházala y pide una explicación.'}</p></div>
<details class="card"><summary>Herramientas · ${S.toolsReady} de ${S.inventory.tools.length} listas</summary>${toolsList()}<p class="small muted">RunExecAi ${esc(S.version)} · ${esc(S.appDir)}</p></details></div></div>`);
}

function connectionSettings() {
  const cards = S.conexiones.map(c => {
    const on = !!c.encendidas?.length;
    return `<article class="card sec">
      <div class="row"><strong class="grow">${esc(c.nombre)}</strong><span class="chip ${c.deRed ? 'amber' : ''}">${c.deRed ? 'De red' : 'Local'}</span> ${on ? 'Encendida para esta sesión' : 'Apagada'}</div>
      <div class="small soft" style="overflow-wrap:anywhere">${esc(c.direccion)} ${esc((c.argumentos || []).join(' '))}</div>
      ${c.acciones.map(action => `<label><input type="checkbox" value="${esc(action.nombre)}" ${c.encendidas?.includes(action.nombre) ? 'checked' : ''} ${on ? 'disabled' : ''}> ${esc(action.etiqueta)} <span class="small muted">(${esc(action.nombre)})</span></label>`).join('')}
      <p class="small muted">${c.tokens ? '≈' + num(c.tokens) + ' tokens de descripción de acciones, según el último registro.' : 'La estimación se mostrará cuando el motor registre las acciones.'}</p>
      <button class="btn btn-s" data-a="switchConnection" data-name="${esc(c.nombre)}" data-op="${on ? 'apagar' : 'encender'}" ${S.running || !S.project ? 'disabled' : ''}>${on ? 'Apagar' : 'Encender para esta sesión'}</button>
    </article>`;
  }).join('');
  return `<section class="card sec" id="connections"><h2>Conexiones (MCP)</h2>
    <p>Elige las acciones de un programa de confianza. Al encenderlo, el motor podrá iniciarlo para consultar sus acciones aunque no las use. Se reiniciará para el siguiente encargo. Cada uso te pedirá permiso.</p>
    ${!S.project ? '<p>Abre un proyecto para encender una conexión.</p>' : ''}${cards || '<p class="muted">Ninguna conexión guardada.</p>'}
    <details><summary>Añadir conexión</summary>
      <label>Nombre corto<input id="cx-name" placeholder="agenda"></label>
      <label>Tipo<select id="cx-type"><option value="local">Local · programa en este equipo</option><option value="red">De red</option></select></label>
      <label>Ruta completa del programa o dirección HTTPS<input id="cx-address"></label>
      <label>Opciones del programa local, una por línea<textarea id="cx-args"></textarea></label>
      <label>Acciones, una por línea. Escribe el identificador, un signo igual y el nombre sencillo<textarea id="cx-actions" placeholder="buscar = Buscar citas"></textarea></label>
      <p class="small caution">No incluyas contraseñas. Estos datos se guardan en este equipo sin cifrar.</p>
      <button class="btn btn-p" data-a="addConnection">Guardar apagada</button>
    </details></section>`;
}
function drawAjustes() {
  const set = { ...S.settings, updateCheck: S.settings.updateCheck !== false, isolation: S.isolation.mode }, inv = S.inventory, u = S.update;
  const seg = (field, options) => `<div class="seg">${options.map(([v, n]) => `<button data-a="set" data-field="${field}" data-value="${v}" class="${String(set[field]) === String(v) ? 'on' : ''}">${n}</button>`).join('')}</div>`;
  const row = (title, help, control, rec) => `<div class="setrow"><div><strong>${title}</strong><div class="help">${help}</div></div><div class="col" style="gap:6px">${control}${rec ? `<div class="small muted">Recomendado: ${rec}</div>` : ''}</div></div>`;
  const dirs = set.extraDirs.map((d, i) => `<div class="row"><span class="mono ell grow">${esc(d)}</span><button class="btn btn-s" data-a="rmdir" data-i="${i}">Quitar</button></div>`).join('');
  let webBox;
  if (!S.project) webBox = `<span class="chip">Apagada</span><div class="small muted">Se enciende dentro de un proyecto, para su sesión.</div>`;
  else if (S.web) webBox = `<div class="row"><span class="chip amber">${I.globe}Encendida en esta sesión</span><button class="btn btn-s" data-a="web" data-on="false">Apagar</button></div>`;
  else if (ui.webAsk) webBox = `<div class="card" style="padding:12px 14px;border-color:var(--amber-line);background:var(--amber-soft)"><strong style="color:var(--amber)">Esto sí sale de tu red</strong><p class="small" style="margin:6px 0 10px">Lo que el modelo escriba como consulta llegará a un buscador público (Exa), y puede llevar nombres de columnas, cifras o frases de tus archivos. RunExecAi te mostrará cada consulta para que la apruebes antes de que salga. Se enciende solo para esta sesión y se apaga sola al cerrarla.</p><div class="row"><button class="btn btn-s" data-a="webask" data-on="false">Dejarla apagada</button><button class="btn btn-s btn-p" data-a="web" data-on="true" ${S.running ? 'disabled' : ''}>Encender solo en esta sesión</button></div></div>`;
  else webBox = `<div class="row"><span class="chip">Apagada</span><button class="btn btn-s" data-a="webask" data-on="true">Encender…</button></div>`;
  let upd = `<div class="row"><span>Tienes la versión <strong>${esc(S.version)}</strong>.</span><button class="btn btn-s" data-a="checkupdate" ${ui.checking ? 'disabled' : ''}>${ui.checking ? 'Buscando…' : 'Buscar ahora'}</button></div>`;
  if (u.available) upd += `<div class="row"><span class="chip green">Versión ${esc(u.version)} disponible</span><button class="btn btn-s btn-p" data-a="update" ${S.running ? 'disabled' : ''}>Descargar y reiniciar</button></div>`;
  else if (u.checked && new Date(u.checked).getFullYear() > 2000) upd += `<div class="small muted">Última consulta: ${hhmm(u.checked)}. ${u.reached ? 'Tienes la más reciente.' : 'No se pudo llegar a GitHub desde esta red.'}</div>`;
  patch($('#pg'), `<div><h1>Ajustes</h1><p class="small muted">Los cambios se guardan solos. Cada uno dice para qué sirve y qué valor conviene.</p></div>
<div class="card sec"><h2>Modelo</h2>${modelFields(false)}</div>
${connectionSettings()}
<div class="card sec"><h2>Habilidades automáticas</h2>
<p>Tras un minuto sin encargos se buscan tareas parecidas en los proyectos recientes. Se eliminan rutas conocidas y datos privados reconocibles. La limpieza puede dejar información sensible.</p>
<p>En este equipo, la comparación necesita el servidor opcional en la carpeta embed. Con Servidor de la red, los extractos se envían al servidor del modelo para compararlos. En ambos modos, para redactar una propuesta se envían de cuatro a seis ejemplos limpios al servidor del modelo. Tú decides si se activa.</p>
<div class="row iso-options">${[['','Apagado'],['local','En este equipo'],['red','Servidor de la red']].map(([v,label]) => `<button class="btn btn-s" data-a="analysis" data-mode="${v}" aria-pressed="${(set.habilidadesAutomaticas || '') === v}">${label}</button>`).join('')}</div>
<label>Similitud mínima <input type="number" min="0.5" max="1" step="0.01" data-f="umbral" value="${Number(set.umbral || 0.80)}"></label></div>
<div class="card sec"><h2>Comportamiento</h2>
${row('Autonomía al empezar cada sesión', 'Con qué nivel arranca. Luego lo cambias cuando quieras.', seg('autonomyDefault', [['todo', 'Pregúntame todo'], ['ejecutar', 'Antes de ejecutar']]), 'Pregúntame todo')}
${row('Aislamiento de comandos', 'Aplica el nivel comprobado al abrir. Con solo archivos, los comandos pueden usar la red. ' + (S.isolation.checking ? 'Comprobando…' : S.isolation.available ? 'En este equipo funciona.' : 'En este equipo no funciona ahora (el detalle está en Permisos).'), seg('isolation', [['auto', 'Automático'], ['off', 'Apagado']]), 'Automático')}
${row('Máximo de pasos por encargo', 'Al llegarle, el agente para. Si quieres que siga, le encargas «continúa».', `<div class="row"><input id="f-steps" class="field" style="width:90px" type="number" min="5" max="300" data-f="maxSteps" value="${set.maxSteps}"><span class="muted">pasos</span></div>`, '40')}</div>
<div class="card sec"><h2>Carpetas</h2><p class="small muted">Además de la carpeta de cada proyecto, el agente puede escribir archivos en estas. Fuera de ellas, sus herramientas de archivos no escriben.</p>${dirs || '<div class="small muted">Ninguna.</div>'}<div><button class="btn btn-s" data-a="choose" data-purpose="extra">${I.plus}Agregar carpeta…</button> <span class="small muted">Recomendado: ninguna</span></div></div>
<div class="card sec"><div class="row"><img src="img/mochila.svg" width="40" height="40" alt=""><h2>Mochila de desarrollo</h2><span class="grow"></span><span class="chip">${S.toolsReady} de ${inv.tools.length} listas</span></div><div>${toolsList()}</div>
<p class="small muted">${inv.runtimeDir ? `Vienen de la carpeta portable <span class="mono">${esc(inv.runtimeDir)}</span>; no se instala nada.` : 'No hay carpeta «runtime» junto al programa: se usan las que este equipo ya tenga.'}${inv.pythonPackages.length ? ` Python trae ${inv.pythonPackages.length} paquetes` : ''}${inv.rPackages.length ? `; R, ${inv.rPackages.length}.` : inv.pythonPackages.length ? '.' : ''} El agente recibe este inventario en cada proyecto.</p>
<div class="row" style="flex-wrap:wrap">${S.mochila && !inv.runtimeDir ? `<button class="btn btn-s btn-p" data-a="choose" data-purpose="zip" ${S.running || S.busy ? 'disabled' : ''}>Elegir ZIP…</button>` : ''}<button class="btn btn-s" data-a="rescan">Revisar de nuevo</button><button class="btn btn-s" data-a="choose" data-purpose="runtime">Elegir la carpeta de herramientas…</button></div></div>
<div class="card sec"><h2>Búsqueda web</h2>${row('Búsqueda web', 'Deja que el agente busque en internet. Viene apagada y no hay forma de dejarla siempre encendida.', webBox)}</div>
<div class="card sec"><h2>Actualizaciones</h2>${row('Buscar versiones nuevas al abrir', 'RunExecAi consulta la página pública de sus versiones en GitHub. No envía nada tuyo ni de tus proyectos. En una red sin internet simplemente no encuentra nada.', seg('updateCheck', [[true, 'Sí'], [false, 'No']]), 'Sí')}${row('Versión', 'Al actualizar se conservan tus ajustes, las herramientas y todos los proyectos.', upd)}</div>
<div class="card sec"><h2>Apariencia</h2>${row('Tema', 'Claro, oscuro o el que use tu sistema.', seg('theme', [['claro', 'Claro'], ['oscuro', 'Oscuro'], ['sistema', 'Del sistema']]), 'Del sistema')}${row('Tamaño de texto', 'Afecta a toda la ventana.', seg('textSize', [['pequeno', 'Pequeño'], ['normal', 'Normal'], ['grande', 'Grande']]), 'Normal')}</div>
<div class="card sec"><h2>Acerca de</h2><p class="soft">RunExecAi ${esc(S.version)} · licencia Apache 2.0 · motor: Zero (rama lean, licencia MIT). Carpeta del programa: <span class="mono">${esc(S.appDir)}</span></p></div>`);
}

// ---------- ventanas ----------

function renderModal() {
  const m = ui.modal;
  const packIcon = '<img src="img/mochila.svg" width="48" height="48" alt="">';
  if (m?.type === 'pack' && (m.checking || m.missing || m.checkError)) return `<div class="dialog" role="dialog" aria-labelledby="vc-title"><header>${packIcon}<h2 id="vc-title">${m.checking ? 'Comprobando la mochila…' : m.checkError ? 'No se pudo comprobar el ZIP' : 'Falta un componente de Microsoft'}</h2></header><div class="content">
${m.checking ? spinner() : m.checkError ? `<p role="alert">${esc(m.checkError)}</p>` : `<p>Python necesita <strong>Microsoft Visual C++ x64</strong>. Solo tienes que instalarlo una vez en este equipo.</p>
<ol><li>Descarga el instalador directamente de Microsoft.</li><li>Abre <strong>VC_redist.x64.exe</strong>, comprueba que el editor sea Microsoft Corporation y sigue las instrucciones. Windows podría pedir permisos de administrador.</li><li>Vuelve aquí y pulsa <strong>Ya lo instalé</strong>.</li></ol>
<div><a class="btn btn-p" href="https://aka.ms/vc14/vc_redist.x64.exe" target="_blank" rel="noopener noreferrer">Descargar de Microsoft ${I.open}</a></div>
<p class="muted small">No se ha movido tu ZIP. Si no tienes internet, puedes traer el instalador oficial de otro equipo.</p>`}</div>
<footer><button class="btn" data-a="closemodal">Cancelar</button>${m.checking ? '' : `<button class="btn" data-a="checkPack">${m.checkError ? 'Reintentar' : 'Ya lo instalé · Comprobar'}</button>`}</footer></div>`;
  if (ui.installing) return `<div class="dialog"><header>${packIcon}<h2>Preparando la mochila</h2></header><div class="content"><div class="row" role="status">${spinner()}${esc(S.busy || 'Preparando archivos…')}</div><p>Puede tardar varios minutos. Mantén la ventana abierta.</p></div></div>`;
  if (m?.type === 'pack') return `<div class="dialog"><header>${packIcon}<h2>¿Usar esta mochila?</h2></header><div class="content">
<div class="pre mono">${esc(m.path)}</div><p>Se moverá el ZIP a <strong>${esc(S.appDir)}</strong> y se extraerá allí en la carpeta <strong>runtime</strong>. El original solo se retira al terminar correctamente. Reserva 5 GB libres.</p>
<p class="soft">Las herramientas trabajarán en tu equipo. La IA seguirá usando el servidor que configures.</p>
<p class="banner warn">Solo continúa si confías en el origen del ZIP. Se ejecutarán programas de la mochila para comprobarlos.</p>
${m.error ? `<div class="pre" role="alert">${esc(m.error)}</div>${m.error.includes('Visual C++') ? '<a href="https://aka.ms/vc14/vc_redist.x64.exe" target="_blank" rel="noopener noreferrer">Actualizar Visual C++ x64 desde Microsoft</a>' : ''}` : ''}</div>
<footer><button class="btn" data-a="closemodal">Cancelar</button><button class="btn btn-p" data-a="installPack">Mover y configurar</button></footer></div>`;
  if (m?.type === 'ready') return `<div class="dialog"><header>${packIcon}<h2>Tu mochila está lista</h2></header><div class="content"><p>La IA usará estas herramientas locales en tu próximo encargo.</p><div>${toolsList()}</div></div><footer><button class="btn btn-p" data-a="closemodal">Continuar</button></footer></div>`;
  if (ui.restarting) return `<div class="dialog"><header><h2>Reiniciando con la versión nueva…</h2></header><div class="content"><div class="row">${spinner(18)}<span>RunExecAi vuelve en unos segundos. No cierres esta ventana.</span></div></div><footer></footer></div>`;
  if (!m) return '';
  if (m.type === 'dir') {
    const d = m.data;
    const zip = m.purpose === 'zip';
    const titles = { zip: 'Elige el ZIP de la mochila', open: 'Abrir una carpeta como proyecto', create: 'Crear una carpeta nueva', extra: 'Agregar una carpeta donde el agente puede escribir', runtime: 'Elegir la carpeta de herramientas portables' };
    const files = zip && d ? d.zips.map((x) => `<button data-a="pack" data-path="${esc(x.path)}"><img src="img/mochila.svg" width="28" height="28" alt=""><strong class="ell">${esc(x.name)}</strong></button>`).join('') || '<p class="small muted" style="padding:10px">Aquí no hay ZIP. Abre otra carpeta.</p>' : '';
    const list = d ? files + d.dirs.map((x) => `<button data-a="cd" data-path="${esc(x.path)}">${I.folder}<span class="ell">${esc(x.name)}</span></button>`).join('') || `<div class="empty small">No tiene carpetas dentro.</div>` : `<div class="empty small">Cargando…</div>`;
    const roots = d ? d.roots.map((r) => `<button class="btn btn-s" data-a="cd" data-path="${esc(r)}">${esc(r)}</button>`).join('') : '';
    return `<div class="dialog"><header><h2>${titles[m.purpose]}</h2></header><div class="content"><div class="row" style="flex-wrap:wrap">${roots}${d && d.parent ? `<button class="btn btn-s" data-a="cd" data-path="${esc(d.parent)}">${I.up}Subir un nivel</button>` : ''}</div>
<input id="dirpath" class="field mono" data-f="dirpath" value="${esc(m.path || (d ? d.path : ''))}" spellcheck="false" aria-label="Ruta de la carpeta"><div class="dirlist">${list}</div>
${m.purpose === 'create' ? `<label for="dirname"><strong>Nombre de la carpeta nueva</strong></label><input id="dirname" class="field" data-f="dirname" value="${esc(m.name || '')}" placeholder="por ejemplo: encuesta-2026">` : ''}</div>
<footer><button class="btn" data-a="closemodal">Cancelar</button>${zip ? '' : `<button class="btn btn-p" data-a="pickdir">${m.purpose === 'create' ? 'Crear aquí y abrir' : 'Usar esta carpeta'}</button>`}</footer></div>`;
  }
  if (m.type === 'auto') {
    const opt = (v, t, s) => `<label class="radio ${m.until === v ? 'on' : ''}"><input type="radio" name="until" data-f="until" value="${v}" ${m.until === v ? 'checked' : ''}><span><strong>${t}</strong><br><span class="small muted">${s}</span></span></label>`;
    return `<div class="dialog"><header><h2>¿Pasar a «Automático en este proyecto»?</h2></header><div class="content"><p>El agente podrá crear, cambiar y borrar archivos y ejecutar comandos <strong>sin preguntarte</strong>, trabajando en <span class="mono">${esc(S.project.root)}</span>.</p>
<p class="soft">${S.isolation.active ? 'Sus comandos usan el aislamiento comprobado al abrir. Consulta el alcance en Permisos. Si pide salir del aislamiento, o un comando nombra una ruta de fuera, te seguirá preguntando.' : 'Sus herramientas de archivos no escriben fuera de esa carpeta. Los comandos corren con tu cuenta, sin aislamiento del sistema en este equipo: RunExecAi te seguirá preguntando si alguno nombra una ruta de fuera, pero no puede vigilar lo que haga un programa por dentro.'} Todo queda en el historial y cada encargo se puede deshacer.</p>
<strong>¿Hasta cuándo?</strong>${opt('encargo', 'Hasta que termine este encargo', `Luego vuelve solo a «${LEVELS[S.level === 'auto' ? 'todo' : S.level].name}», el nivel que tienes ahora.`)}${opt('sesion', 'Hasta que cierre esta sesión', `La siguiente sesión empieza otra vez en «${LEVELS[S.settings.autonomyDefault].name}».`)}</div>
<footer><button class="btn" data-a="closemodal">Seguir como estoy</button><button class="btn btn-p" data-a="confirmauto">${I.bolt}Pasar a automático</button></footer></div>`;
  }
  if (m.type === 'undo') {
    const p = m.plan;
    const group = (title, list, note) => (list.length ? `<div><strong>${title}</strong> <span class="small muted">${note}</span><div class="pre mono" style="max-height:140px">${list.map(esc).join('\n')}</div></div>` : '');
    const nothing = !p.remove.length && !p.restore.length && !p.unrecoverable.length;
    return `<div class="dialog"><header><h2>Deshacer ${m.encargos.length > 1 ? `los encargos ${m.encargos[0]} a ${m.encargos[m.encargos.length - 1]}` : `el encargo ${m.n}`}</h2></header><div class="content"><p>Los archivos del proyecto vuelven a como estaban justo antes de ese encargo.${m.encargos.length > 1 ? ' Los encargos posteriores también se deshacen, porque su trabajo está encima.' : ''} Nada se destruye: lo que se retire queda en <span class="mono">.runexecai/papelera</span>.</p>
${nothing ? '<p class="soft">Los archivos ya están como entonces; solo se marcará como deshecho.</p>' : ''}${group('Se retiran', p.remove, '(los creó después)')}${group('Vuelven a su versión anterior', p.restore, '')}${group('No se pueden devolver', p.unrecoverable, '(pesan más de 8 MB y no se guardó copia)')}</div>
<footer><button class="btn" data-a="closemodal">No deshacer</button><button class="btn btn-p" data-a="confirmundo">${I.undo}Deshacer</button></footer></div>`;
  }
  if (m.type === 'preview') {
    const d = m.data;
    let body = `<div class="empty">No se puede mostrar aquí. Ábrelo con el programa del sistema.</div>`;
    if (d.kind === 'imagen') body = `<div style="text-align:center"><img src="/api/raw?path=${encodeURIComponent(d.path)}&t=${encodeURIComponent(TOKEN)}&v=${d.mod}" alt="" style="max-width:100%;max-height:62vh;background:#fff;border-radius:4px"></div>`;
    else if (d.kind === 'texto') body = `<div class="pre mono" style="max-height:62vh">${esc(d.text)}</div>`;
    else if (d.kind === 'tabla') body = `<div class="scroll" style="max-height:62vh;border:1px solid var(--line);border-radius:6px"><table class="t"><thead><tr>${d.rows[0].map((c) => `<th>${esc(c)}</th>`).join('')}</tr></thead><tbody>${d.rows.slice(1).map((r) => `<tr>${r.map((c) => `<td>${esc(c)}</td>`).join('')}</tr>`).join('')}</tbody></table></div>`;
    const note = d.cut ? 'Se muestra solo el principio.' : d.kind === 'tabla' ? `${plural(d.rowCount, 'fila', 'filas')} × ${d.columns} columnas${d.rowCount > 30 ? ' · se muestran las primeras 30' : ''}` : '';
    return `<div class="dialog wide"><header><h2 class="mono ell">${esc(d.path)}</h2><span class="grow"></span><span class="small muted">${bytes(d.size)}</span></header><div class="content">${body}<div class="small muted">${note}</div></div><footer><button class="btn" data-a="open" data-path="${esc(d.path)}">${I.open}Abrir con el programa del sistema</button><button class="btn btn-p" data-a="closemodal">Cerrar</button></footer></div>`;
  }
  if (m.type === 'diff') {
    const lines = m.lines.map((l) => `<div class="${l.op === '+' ? 'a' : l.op === '-' ? 'd' : ''}">${l.op === ' ' ? '&nbsp;' : l.op} ${esc(l.text)}</div>`).join('');
    const added = m.lines.filter((l) => l.op === '+').length, removed = m.lines.filter((l) => l.op === '-').length;
    return `<div class="dialog wide"><header><h2 class="mono ell">${esc(m.path)}</h2><span class="grow"></span><span class="small muted">${m.created ? 'Archivo nuevo en esta sesión' : `+${added} líneas · −${removed} líneas respecto a como estaba antes`}</span></header><div class="content"><div class="diff">${lines || '<div>Sin diferencias.</div>'}</div></div><footer><button class="btn btn-p" data-a="closemodal">Cerrar</button></footer></div>`;
  }
  return '';
}

async function openChooser(purpose, path) {
  ui.modal = { type: 'dir', purpose, path: '', data: null, name: '' };
  render();
  await cd(path || '');
}

async function cd(path) {
  try {
    const data = await api('fs/list?path=' + encodeURIComponent(path) + (ui.modal.purpose === 'zip' ? '&zip=1' : ''));
    if (ui.modal && ui.modal.type === 'dir') { ui.modal.data = data; ui.modal.path = data.path; }
  } catch (err) { toast(err.message); }
  render();
}

// ---------- acciones ----------

const actions = {
  skipPack() { ui.skipPack = true; render(); },
  pack(el) { ui.modal = { type: 'pack', path: el.dataset.path }; actions.checkPack(); },
  async checkPack() {
    const m = ui.modal;
    m.checking = true;
    m.checkError = '';
    render();
    try {
      const result = await api('tools/check', { path: m.path });
      if (result.faltaVisualCPP && m.missing) toast('Aún falta Visual C++ x64. Termina la instalación o reinicia si Windows lo pide.');
      m.missing = result.faltaVisualCPP;
    } catch (err) {
      m.checkError = err.message;
    } finally {
      m.checking = false;
      render();
    }
  },
  async installPack() {
    const m = ui.modal;
    ui.installing = true;
    render();
    try {
      await api('tools/install', { path: m.path });
      ui.modal = { type: 'ready' };
    } catch (err) {
      m.error = err.message;
    } finally {
      ui.installing = false;
      await refresh();
      render();
    }
  },
  review() {
    ui.view = 'bitacora';
    delete $('#view').dataset.side;
    render();
    $('.ask')?.scrollIntoView({ block: 'center' });
  },
  side(el) { $('#view').dataset.side = el.dataset.side; },
  idea(el) {
    const box = $('#composer');
    box.setRangeText((box.value ? '\n' : '') + ideas[el.dataset.i][2], box.value.length, box.value.length, 'end');
    box.focus();
    grow(box);
  },
  view(el) { ui.view = el.dataset.view; if (ui.view === 'memoria') ui.shown = ''; render(); },
  home() { if (S.project) { if (S.running) { toast('Hay un encargo en curso. Detenlo o espera a que termine.'); return; } act('project/close').then(() => { ui.view = 'inicio'; render(); }); } else { ui.view = 'inicio'; render(); } },
  stop() { act('stop'); },
  send() { sendEncargo(); },
  level(el) {
    const level = el.dataset.level;
    if (level === S.level) return;
    if (level === 'auto') { ui.modal = { type: 'auto', until: 'encargo' }; render(); return; }
    act('autonomy', { level });
  },
  confirmauto() { const until = ui.modal.until; ui.modal = null; act('autonomy', { level: 'auto', until }); },
  decide(el) { if (S.pending) act('permission', { id: S.pending.id, decision: el.dataset.d }); },
  filterSteps(el) {
    const n = Number(el.dataset.n), kind = el.dataset.kind;
    ui.filter = ui.filter?.n === n && ui.filter.kind === kind ? null : {n, kind};
    ui.openEnc.add(n); render();
  },
  isopanel() { ui.isopanel = !ui.isopanel; render(); },
  isochange(el) {
    const isolation = el.dataset.value;
    if (isolation === S.isolation.mode || S.running || S.isolation.checking) return;
    if (isolation === 'off' && !window.confirm('Los comandos aprobados podrán modificar archivos fuera del proyecto con los permisos de tu cuenta. ¿Quieres quitar el aislamiento?')) return;
    act('settings', {isolation});
  },
  analysis(el) {
    const mode = el.dataset.mode;
    if (mode && !window.confirm('La comparación revisará encargos de proyectos recientes. Para redactar propuestas se enviarán ejemplos limpios al servidor del modelo.' + (mode === 'red' ? ' También recibirá los extractos para compararlos.' : '') + ' ¿Continuar?')) return;
    act('settings',{habilidadesAutomaticas:mode});
  },
  skills() { if (!S.project) return toast('Abre un proyecto para gestionar las habilidades.'); ui.view = 'habilidades'; render(); },
  async skill(el) {
    const action = el.dataset.action, name = el.dataset.name;
    if (action === 'activar' && !window.confirm('La IA podrá consultar estas instrucciones en tus proyectos. Los permisos se mantienen. ¿Activar?')) return;
    await act('habilidad', {action, name});
  },
  async createSkill() {
    const result = await act('habilidad', {action:'crear', name: $('#sk-name').value, description: $('#sk-purpose').value, body: $('#sk-body').value});
    if (result) toast('Guardada en Pausadas. Revisa el texto antes de activarla.');
  },
  usedSkill(el) { ui.view = 'bitacora'; ui.openEnc.add(Number(el.dataset.n)); ui.filter = null; render(); document.querySelector('[data-a=enc][data-n="' + el.dataset.n + '"]')?.scrollIntoView({block:'center'}); },
  connections() { ui.view = 'ajustes'; render(); $('#connections')?.scrollIntoView({block:'start'}); },
  async addConnection() {
    const acciones = $('#cx-actions').value.trim().split('\n').map(line => {
      const [key,...label] = line.split('=');
      return {nombre:key.trim(), etiqueta:label.join('=').trim()};
    });
    const deRed = $('#cx-type').value === 'red';
    const argumentos = $('#cx-args').value.split('\n').map(x => x.trim()).filter(Boolean);
    await act('conexion', {operacion:'crear', nombre:$('#cx-name').value.trim(), deRed, direccion:$('#cx-address').value.trim(), argumentos, acciones}, 'Conexión guardada y apagada.');
  },
  async switchConnection(el) {
    const nombre = el.dataset.name, operacion = el.dataset.op;
    const encendidas = [...el.closest('article').querySelectorAll('input:checked')].map(x => x.value);
    if (operacion === 'encender') {
      const c = S.conexiones.find(x => x.nombre === nombre);
      if (!encendidas.length) return toast('Selecciona al menos una acción.');
      if (!window.confirm((c.deRed ? 'El motor se conectará a ' : 'El motor podrá iniciar el programa ') + c.direccion + ' al atender encargos durante esta sesión. Se intercambiarán datos de inicio antes de consultar una acción. Cada uso requiere tu permiso. ¿Continuar?')) return;
    }
    await act('conexion',{operacion,nombre,encendidas});
  },
  enc(el) { ui.filter = null; const n = Number(el.dataset.n); ui.openEnc.has(n) ? ui.openEnc.delete(n) : ui.openEnc.add(n); render(); },
  step(el) { const k = el.dataset.key; ui.openStep.has(k) ? ui.openStep.delete(k) : ui.openStep.add(k); render(); },
  unqueue(el) { act('queue/remove', { index: el.dataset.i }); },
  dir(el) { const p = el.dataset.path; ui.closed.has(p) ? ui.closed.delete(p) : ui.closed.add(p); render(); },
  treemode(el) { ui.treeMode = el.dataset.m; render(); },
  select(el) { ui.sel = el.dataset.path; if (currentView() !== 'bitacora') ui.view = 'bitacora'; render(); },
  mention(el) { const box = $('#composer'); if (box) { box.value += (box.value && !box.value.endsWith(' ') ? ' ' : '') + el.dataset.path + ' '; box.focus(); grow(box); } },
  open(el) { act('open', { path: el.dataset.path, mode: 'abrir' }); },
  reveal(el) { act('open', { path: el.dataset.path, mode: 'mostrar' }); },
  async preview(el) { try { ui.modal = { type: 'preview', data: await api('file?path=' + encodeURIComponent(el.dataset.path)) }; } catch (err) { toast(err.message); } render(); },
  async diff(el) { try { const d = await api('diff?path=' + encodeURIComponent(el.dataset.path)); ui.modal = { type: 'diff', path: el.dataset.path, lines: d.lines, created: d.created }; } catch (err) { toast(err.message); } render(); },
  async undo(el) { const n = Number(el.dataset.n); try { const d = await api('undo/preview?n=' + n); ui.modal = { type: 'undo', n, plan: d.plan, encargos: d.encargos }; } catch (err) { toast(err.message); } render(); },
  confirmundo() { const n = ui.modal.n; ui.modal = null; act('undo', { N: n }, 'Listo: los archivos volvieron a como estaban.'); },
  revoke(el) { act('rules/revoke', { id: el.dataset.id }); },
  hist(el) { ui.hist = el.dataset.k; render(); },
  summarize(el) { act('session/summarize', { id: el.dataset.id }); },
  mem(el) { ui.mem.sel = el.dataset.id; ui.mem.detail = null; loadMemory(); },
  async resume(el) { if (await act('session/resume', { id: el.dataset.id }, 'Sesión retomada: el agente parte de su resumen.')) { ui.view = 'bitacora'; render(); } },
  async newsession() { if (await act('session/new', {}, 'Sesión guardada en Memoria. Empiezas una nueva.')) { ui.view = 'bitacora'; ui.mem.list = null; render(); } },
  compact() { toast('Resumiendo la conversación… puede tardar un momento.'); act('session/compact', {}, 'Conversación resumida: la memoria de trabajo quedó libre.'); },
  set(el) { if (el.dataset.field === 'isolation') return actions.isochange(el); let value = el.dataset.value; if (value === 'true') value = true; if (value === 'false') value = false; act('settings', { [el.dataset.field]: value }); },
  async testmodel() {
    const f = form();
    ui.testing = true; render();
    try {
      const out = await api('model/test', { URL: f.modelURL, Key: f.apiKey, Model: f.modelName, Save: true });
      if (out.ok) { ui.formDirty = false; toast('El servidor responde. Guardado.'); }
    } catch (err) { toast(err.message); }
    ui.testing = false;
    await refresh();
  },
  rescan() { act('tools/rescan', {}, 'Herramientas revisadas.'); },
  isocheck() { act('isolation/check', {}); },
  rmdir(el) { const dirs = S.settings.extraDirs.filter((_, i) => i !== Number(el.dataset.i)); act('settings', { extraDirs: dirs }); },
  choose(el) { openChooser(el.dataset.purpose, el.dataset.purpose === 'runtime' ? S.inventory.runtimeDir : ''); },
  cd(el) { cd(el.dataset.path); },
  closemodal() { ui.modal = null; render(); },
  async pickdir() {
    const m = ui.modal;
    const path = (m.path || '').trim();
    if (!path) return;
    if (m.purpose === 'open') { ui.modal = null; if (await act('project/open', { path })) { ui.view = 'bitacora'; render(); } }
    else if (m.purpose === 'create') { const name = (m.name || '').trim(); if (!name) { toast('Ponle nombre a la carpeta nueva.'); return; } ui.modal = null; if (await act('project/create', { parent: path, name })) { ui.view = 'bitacora'; render(); } }
    else if (m.purpose === 'extra') { ui.modal = null; act('settings', { extraDirs: [...S.settings.extraDirs, path] }); }
    else if (m.purpose === 'runtime') { ui.modal = null; act('settings', { runtimeDir: path }, 'Carpeta de herramientas cambiada.'); }
  },
  async openproject(el) { if (await act('project/open', { path: el.dataset.path })) { ui.view = 'bitacora'; render(); } },
  forget(el) { act('project/forget', { path: el.dataset.path }); },
  webask(el) { ui.webAsk = el.dataset.on === 'true'; render(); },
  web(el) { ui.webAsk = false; act('web', { on: el.dataset.on }); },
  async checkupdate() { ui.checking = true; render(); try { const u = await api('update/check', {}); toast(u.available ? `Hay una versión nueva: ${u.version}.` : u.reached ? 'Ya tienes la versión más reciente.' : 'No se pudo llegar a GitHub desde esta red.'); } catch (err) { toast(err.message); } ui.checking = false; refresh(); },
  async update() {
    const before = S.version;
    try { await api('update/install', {}); } catch (err) { toast(err.message); refresh(); return; }
    ui.restarting = true; render();
    for (let i = 0; i < 90; i++) {
      await new Promise((r) => setTimeout(r, 1000));
      try { const ping = await (await fetch('/api/ping')).json(); if (ping.version && ping.version !== before) { location.reload(); return; } } catch (e) { /* aún reiniciando */ }
    }
    ui.restarting = false; toast('La versión nueva no arrancó sola. Cierra y vuelve a abrir RunExecAi.'); render();
  },
};

function grow(box) { box.style.height = 'auto'; box.style.height = Math.min(160, box.scrollHeight) + 'px'; }

function sendEncargo() {
  const box = $('#composer');
  if (!box) return;
  const text = box.value.trim();
  if (!text) { box.focus(); return; }
  box.value = ''; grow(box);
  api('encargo', { text }).then(() => { refresh(); const log = $('#log'); if (log) setTimeout(() => { log.scrollTop = log.scrollHeight; }, 200); }).catch((err) => { box.value = text; grow(box); toast(err.message); });
}

document.addEventListener('click', (ev) => {
  if (ui.installing) return;
  if (ev.target.id === 'modal' && ui.modal && !ui.restarting) { ui.modal = null; render(); return; }
  const el = ev.target.closest('[data-a]');
  if (!el || el.disabled) return;
  if (el.tagName === 'A') ev.preventDefault();
  const fn = actions[el.dataset.a];
  if (fn) fn(el, ev);
});

document.addEventListener('input', (ev) => {
  const el = ev.target, f = el.dataset && el.dataset.f;
  if (el.id === 'composer') { grow(el); $('#available').textContent = `Disponible para este encargo · ${levelText()} · ${availableSkills(el.value)} · Conexiones: ${enabledConnections().map(c=>c.nombre).join(', ') || 'ninguna'}`; return; }
  if (!f) return;
  if (f === 'modelURL' || f === 'apiKey') { form()[f] = el.value; ui.formDirty = true; }
  else if (f === 'dirpath') ui.modal.path = el.value;
  else if (f === 'dirname') ui.modal.name = el.value;
  else if (f === 'memq') { ui.mem.q = el.value; clearTimeout(memTimer); memTimer = setTimeout(loadMemory, 250); }
});
document.addEventListener('change', (ev) => {
  const el = ev.target, f = el.dataset && el.dataset.f;
  if (f === 'umbral') act('settings',{umbral:Number(el.value)});
  else if (f === 'modelName') act('settings', { modelName: el.value }).then(() => actions.testmodel());
  else if (f === 'maxSteps') act('settings', { maxSteps: Number(el.value) });
  else if (f === 'until') { ui.modal.until = el.value; render(); }
  else if (f === 'dirpath') cd(el.value);
});
document.addEventListener('keydown', (ev) => {
  if (ui.installing) { ev.preventDefault(); return; }
  const el = ev.target;
  const typing = ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName);
  if (el.id === 'composer' && ev.key === 'Enter' && !ev.shiftKey && !ev.isComposing) { ev.preventDefault(); sendEncargo(); return; }
  if (el.id === 'dirpath' && ev.key === 'Enter') { ev.preventDefault(); cd(el.value); return; }
  if ((el.id === 'f-url' || el.id === 'f-key') && ev.key === 'Enter') { ev.preventDefault(); actions.testmodel(); return; }
  if (ev.key === 'Escape') {
    if (ui.modal && !ui.restarting) { ui.modal = null; render(); return; }
    if (typing && el.id !== 'composer') return;
    if (S && S.pending) { act('permission', { id: S.pending.id, decision: 'rechazar' }); return; }
    if (S && S.running && !typing) act('stop');
    return;
  }
  if (ev.key === 'Enter' && !ev.repeat && !ui.modal && S?.pending && el === document.body && $('.ask')?.offsetHeight) {
    ev.preventDefault();
    act('permission', { id: S.pending.id, decision: 'una' });
  }
});

// Relojes: se actualizan cada segundo sin volver a dibujar la pantalla.
function tick() {
  const now = Date.now();
  document.querySelectorAll('[data-since]').forEach((el) => {
    const secs = Math.max(0, Math.floor((now - new Date(el.dataset.since).getTime()) / 1000));
    el.textContent = `${Math.floor(secs / 60)}:${String(secs % 60).padStart(2, '0')}`;
  });
  document.querySelectorAll('[data-mins]').forEach((el) => {
    const mins = Math.max(0, Math.floor((now - new Date(el.dataset.mins).getTime()) / 60000));
    el.textContent = mins < 1 ? 'menos de 1 min' : `${mins} min`;
  });
}
setInterval(tick, 1000);
window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => S && render());

const start = location.hash.replace('#', '');
if (start) ui.view = start;
refresh().then(listen);
