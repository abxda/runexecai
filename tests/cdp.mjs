// Controlador mínimo de Chrome o Edge por DevTools, para manejar la interfaz
// de verdad en las pruebas. Necesita Node 22 o posterior (WebSocket global).
import { spawn } from 'node:child_process';
import { existsSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function findBrowser() {
  if (process.env.CHROME) return process.env.CHROME;
  const candidates = process.platform === 'win32'
    ? ['C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe', 'C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe',
       'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe', 'C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe']
    : process.platform === 'darwin'
      ? ['/Applications/Google Chrome.app/Contents/MacOS/Google Chrome']
      : ['/usr/bin/google-chrome', '/usr/bin/chromium', '/usr/bin/chromium-browser'];
  const found = candidates.find((path) => existsSync(path));
  if (!found) throw new Error('no encontré Chrome ni Edge; indica la ruta en la variable CHROME');
  return found;
}

export async function browser(url, { width = 1440, height = 900 } = {}) {
  const profile = mkdtempSync(join(tmpdir(), 'rx-chrome-'));
  const flags = ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${profile}`, `--window-size=${width},${height}`,
    '--no-first-run', '--disable-gpu', '--hide-scrollbars'];
  if (process.env.CI) flags.push('--no-sandbox');
  const proc = spawn(findBrowser(), [...flags, 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
  const wsURL = await new Promise((resolve, reject) => {
    let buffer = '';
    proc.stderr.on('data', (data) => { buffer += data; const m = buffer.match(/DevTools listening on (ws:\/\/\S+)/); if (m) resolve(m[1]); });
    setTimeout(() => reject(new Error('el navegador no arrancó: ' + buffer.slice(0, 400))), 30000);
  });
  const port = new URL(wsURL).port;
  const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
  const ws = new WebSocket(targets.find((t) => t.type === 'page').webSocketDebuggerUrl);
  await new Promise((r) => (ws.onopen = r));
  let id = 0;
  const waiting = new Map();
  const errors = [];
  ws.onmessage = (event) => {
    const msg = JSON.parse(event.data);
    if (msg.id && waiting.has(msg.id)) {
      const { resolve, reject } = waiting.get(msg.id);
      waiting.delete(msg.id);
      if (msg.error) reject(new Error(msg.error.message)); else resolve(msg.result);
    } else if (msg.method === 'Runtime.exceptionThrown') {
      errors.push('excepción: ' + (msg.params.exceptionDetails.exception?.description || msg.params.exceptionDetails.text).slice(0, 400));
    } else if (msg.method === 'Runtime.consoleAPICalled' && msg.params.type === 'error') {
      errors.push('consola: ' + msg.params.args.map((a) => a.value ?? a.description).join(' ').slice(0, 300));
    } else if (msg.method === 'Log.entryAdded' && msg.params.entry.level === 'error') {
      errors.push('registro: ' + msg.params.entry.text.slice(0, 300) + ' ' + (msg.params.entry.url || ''));
    }
  };
  const send = (method, params = {}) => new Promise((resolve, reject) => { waiting.set(++id, { resolve, reject }); ws.send(JSON.stringify({ id, method, params })); });
  await send('Runtime.enable'); await send('Page.enable'); await send('Log.enable');
  await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false });
  const q = JSON.stringify;
  const api = {
    errors,
    async go(address) { await send('Page.navigate', { url: address }); await sleep(900); },
    async js(expression) {
      const r = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
      if (r.exceptionDetails) throw new Error('js: ' + (r.exceptionDetails.exception?.description || r.exceptionDetails.text));
      return r.result.value;
    },
    async shot(file) { const r = await send('Page.captureScreenshot', { format: 'png' }); writeFileSync(file, Buffer.from(r.data, 'base64')); },
    async click(selector) {
      const found = await api.js(`(() => { const e = document.querySelector(${q(selector)}); if (!e) return false; e.click(); return true; })()`);
      if (!found) throw new Error('no encontré ' + selector);
      await sleep(350);
    },
    async type(selector, value) {
      await api.js(`(() => { const e = document.querySelector(${q(selector)}); if (!e) throw new Error('falta ' + ${q(selector)}); e.focus(); e.value = ${q(value)}; e.dispatchEvent(new Event('input', { bubbles: true })); })()`);
      await sleep(150);
    },
    async key(selector, key) {
      await api.js(`document.querySelector(${q(selector)}).dispatchEvent(new KeyboardEvent('keydown', { key: ${q(key)}, bubbles: true, cancelable: true }))`);
      await sleep(300);
    },
    async until(expression, timeout = 60000, each) {
      const start = Date.now();
      while (Date.now() - start < timeout) {
        if (await api.js(expression)) return;
        if (each) await each();
        await sleep(400);
      }
      throw new Error('no llegó: ' + expression);
    },
    text: (selector) => api.js(`(document.querySelector(${q(selector)}) || {}).innerText || ''`),
    close() { try { ws.close(); } catch (e) { /* ya cerrado */ } proc.kill(); },
  };
  if (url) await api.go(url);
  return api;
}
