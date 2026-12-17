// Prueba la interfaz de un paquete de RunExecAi ya descomprimido, manejándola
// en Chrome o Edge sin ventana, contra el modelo simulado. Deja capturas.
//
//   node tests/ui.mjs <carpeta RunExecAi> <carpeta de trabajo> <carpeta de capturas>
import { spawn, execFileSync } from 'node:child_process';
import { writeFileSync, copyFileSync, existsSync, mkdirSync, readFileSync, rmSync } from 'node:fs';
import { createServer } from 'node:net';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { browser, sleep } from './cdp.mjs';

const [appDir, workDir, shotsDir] = process.argv.slice(2).map((p) => resolve(p));
const here = dirname(fileURLToPath(import.meta.url));
const win = process.platform === 'win32';
mkdirSync(workDir, { recursive: true });
mkdirSync(shotsDir, { recursive: true });

const freePort = () => new Promise((done) => { const s = createServer(); s.listen(0, '127.0.0.1', () => { const { port } = s.address(); s.close(() => done(port)); }); });
const modelPort = await freePort();
const model = spawn(win ? 'python' : 'python3', [join(here, 'fake_model.py'), String(modelPort)], { stdio: 'inherit' });

const lockPath = join(appDir, 'data', 'runexecai.lock');
rmSync(lockPath, { force: true });
mkdirSync(dirname(lockPath), {recursive:true});
if (!existsSync(join(dirname(lockPath),'runexecai.json'))) writeFileSync(join(dirname(lockPath),'runexecai.json'),JSON.stringify({updateCheck:false}));
const app = spawn(join(appDir, win ? 'runexecai.exe' : 'runexecai'), ['--no-browser'], { stdio: 'ignore' });
for (let i = 0; i < 150 && !existsSync(lockPath); i++) await sleep(200);
await sleep(300);
const lock = JSON.parse(readFileSync(lockPath, 'utf8'));
const b = await browser(`http://127.0.0.1:${lock.port}/`);

let failed = 0;
const step = async (name, fn) => {
  try { await fn(); console.log('ok    ' + name); } catch (err) {
    failed++;
    console.log('FALLA ' + name + '  -> ' + String(err.message).slice(0, 300));
    await b.shot(join(shotsDir, 'falla-' + name.replace(/[^a-z0-9]+/gi, '_') + '.png')).catch(() => {});
  }
};
const shot = (name) => b.shot(join(shotsDir, name + '.png'));
const idle = `document.querySelector('[data-a=stop]') && document.querySelector('[data-a=stop]').disabled`;
const says = (text) => `document.body.innerText.toLowerCase().includes(${JSON.stringify(text.toLowerCase())})`;

await step('el primer arranque pide el modelo', async () => { await b.until(says('dónde está tu modelo'), 15000); await shot('01-primer-arranque'); });
await step('probar y guardar el modelo lleva a los proyectos', async () => {
  await b.type('#f-url', `127.0.0.1:${modelPort}/v1/models/`); await b.click('[data-a=testmodel]');
  await b.until(says('Recientes'), 30000); await shot('02-proyectos');
});
await step('crear un proyecto con el selector de carpetas', async () => {
  await b.click('[data-a=choose][data-purpose=create]'); await b.until(`!!document.querySelector('#dirpath')`, 8000);
  await b.type('#dirpath', workDir); await b.key('#dirpath', 'Enter'); await sleep(600);
  await b.type('#dirname', 'Proyecto de prueba'); await shot('03-selector'); await b.click('[data-a=pickdir]');
  await b.until(`!!document.querySelector('#composer')`, 10000);
});
await step('la franja en reposo distingue disponibilidad de uso', async () => {
  await b.until(`document.querySelectorAll('.status-item').length === 3 && !document.querySelector('.status-item.using') && !!document.querySelector('#available')`, 6000);
});
await step('vista Habilidades y biblioteca vacía', async () => {
  await b.click('nav [data-view=habilidades]');
  await b.until(says('Nueva habilidad'), 5000);
  await shot('15-habilidades');
  await b.click('nav [data-view=bitacora]');
});
await step('el ejemplo se puede editar y el borrador sobrevive al cambio de vista', async () => {
  await shot('03-proyecto');
  await b.click('[data-a=idea]');
  const draft = await b.js(`document.querySelector('#composer').value`);
  if (!draft || !await b.js(idle)) throw new Error('el ejemplo debe quedar sin enviar');
  await b.click('nav [data-view=permisos]');
  await b.click('nav [data-view=bitacora]');
  if (draft !== await b.js(`document.querySelector('#composer').value`)) throw new Error('se perdió el borrador');
});
await step('un encargo se detiene a pedir permiso', async () => {
  await b.type('#composer', 'PRUEBA-ARCHIVO: crea el archivo y ejecuta el comando.'); await b.key('#composer', 'Enter');
  await b.until(`!!document.querySelector('.ask')`, 60000); if (await b.js(`!!document.querySelector('.status-item.using')`)) throw new Error('una solicitud no es una ejecución');
  await sleep(400); await shot('04-espera-tu-decision');
});
await step('desde Ajustes puedo volver a revisar la solicitud pendiente', async () => {
  await b.click('nav [data-view=ajustes]');
  await b.until(`document.querySelector('[data-a=review]')?.offsetHeight > 0`, 5000);
  await b.key('body', 'Enter');
  await b.click('[data-a=review]');
  await b.until(`document.querySelector('.ask')?.offsetHeight > 0`, 5000);
});
await step('permitir con el botón y terminar', async () => {
  let given = 0;
  await b.until(idle, 120000, async () => { if (await b.js(`!!document.querySelector('.ask [data-d=una]')`)) { given++; await b.click('.ask [data-d=una]'); } });
  if (given !== 2) throw new Error('se esperaban 2 permisos y fueron ' + given);
  await b.until(says('marcador-rx-5519'), 8000); await sleep(500); await shot('05-terminado');
});
await step('el archivo creado aparece en el mapa y se puede ver', async () => {
  await b.until(`[...document.querySelectorAll('.tree [data-a=select]')].some(e => e.innerText.includes('prueba.txt'))`, 8000);
  await b.click('.tree [data-a=select]'); await sleep(600); await b.click('[data-a=preview]');
  await b.until(says('escrito por la prueba'), 6000); await shot('06-vista-previa'); await b.click('[data-a=closemodal]');
});
await step('pasar a automático exige confirmación', async () => {
  await b.click('.panel [data-level=auto]'); await b.until(says('Hasta cuándo'), 5000); await shot('07-confirmar-automatico');
  await b.click('[data-a=confirmauto]'); await b.until(`document.querySelector('#app').classList.contains('auto')`, 5000);
});
await step('en automático corre sin preguntar y vuelve solo al nivel anterior', async () => {
  await b.type('#composer', 'PRUEBA-PYTHON: ejecuta Python.'); await b.key('#composer', 'Enter'); await sleep(800);
  let asked = 0;
  await b.until(idle, 120000, async () => { if (await b.js(`!!document.querySelector('.ask')`)) { asked++; await b.click('.ask [data-d=una]'); } });
  if (asked) throw new Error('preguntó ' + asked + ' veces');
  await b.until(`!document.querySelector('#app').classList.contains('auto')`, 5000);
  await b.until(says('42'), 5000); await shot('08-automatico-terminado');
});
for (const [view, mark, file] of [['gasto', 'Por encargo', '09-gasto'], ['permisos', 'Historial', '10-permisos'], ['memoria', 'Resumen de lo logrado', '11-memoria'], ['ajustes', 'Apariencia', '12-ajustes']]) {
  await step('vista ' + view, async () => { await b.click(`nav [data-view=${view}]`); await b.until(says(mark), 8000); await sleep(500); await shot(file); });
}
await step('tema oscuro', async () => {
  await b.click('[data-field=theme][data-value=oscuro]'); await b.until(`document.querySelector('#app').classList.contains('oscuro')`, 5000);
  await b.click('nav [data-view=bitacora]'); await sleep(700); await shot('13-oscuro');
});
await step('deshacer un encargo', async () => {
  await b.js(`[...document.querySelectorAll('[data-a=undo]')][0].click()`); await b.until(says('No deshacer'), 6000); await shot('14-deshacer');
  await b.click('[data-a=confirmundo]'); await b.until(says('deshecho'), 8000);
  await b.until(`![...document.querySelectorAll('.tree [data-a=select]')].some(e => e.innerText.includes('prueba.txt'))`, 8000);
});
const post = (path, body) => b.js(`fetch('/api/' + ${JSON.stringify(path)}, {method:'POST',headers:{'X-Token':${JSON.stringify(lock.token)},'Content-Type':'application/json'},body:${JSON.stringify(JSON.stringify(body))}}).then(r=>r.json())`);
const submit = async text => { await b.type('#composer',text); await b.key('#composer','Enter'); };
const server = join(appDir, 'simulador.exe');
await step('una habilidad solo cuenta cuando se consulta', async () => {
  await post('habilidad',{action:'crear',name:'ordenar-00',description:'Ordenar recibos',body:'Revisa las fechas.'});
  await post('habilidad',{action:'activar',name:'ordenar-00'});
  await b.until(says('1 disponible'),7000);
  await submit('PRUEBA-HABILIDAD');
  await b.until(says('1 habilidad consultada'),45000);
  await b.click('[data-kind=habilidad]');
  await b.until(says('Consultó la habilidad ordenar-00'),5000); await shot('16-consulta');
});
await step('el comando se anuncia tras el permiso',async()=>{
  execFileSync('go',['build','-o',server,'./tests/fake_mcp'],{cwd:dirname(here)});
  copyFileSync(server,join(workDir,'Proyecto de prueba','reloj.exe'));
  await submit('PRUEBA-LENTA');
  await b.until(`!!document.querySelector('.ask')`,30000);
  if (await b.js(`!!document.querySelector('.status-item.using')`)) throw new Error('inicio antes del permiso');
  await b.click('.ask [data-d=una]');
  await b.until(`!!document.querySelector('.status-item.using') && document.body.innerText.includes('Ahora')`,15000);
  await shot('17-comando');
  await b.until(idle,30000);
});
await step('la conexión muestra destino, permiso y uso',async()=>{
  await post('conexion',{operacion:'crear',nombre:'prueba',direccion:server,acciones:[{nombre:'echo',etiqueta:'Repetir texto'}]});
  await post('conexion',{operacion:'encender',nombre:'prueba',encendidas:['echo']});
  await b.until(says('1 encendida'),5000);
  await submit('PRUEBA-CONEXION');
  await b.until(says('Contenido que se enviaría'),45000);
  await shot('18-permiso-conexion');
  await b.click('.ask [data-d=una]');
  await b.until(says('Usando: prueba'),10000); await shot('19-conexion');
  await b.until(says('1 uso de conexión'),30000);
  await b.click('[data-kind=conexion]');
  await b.until(says('Usó la conexión prueba'),5000);
  await shot('20-resumen');
});
await step('sin errores en el navegador', async () => { if (b.errors.length) throw new Error(b.errors.join(' | ')); });

await b.js(`fetch('/api/quit', { method: 'POST', headers: { 'X-Token': ${JSON.stringify(lock.token)}, 'Content-Type': 'application/json' }, body: '{}' }).then(() => true).catch(() => true)`).catch(() => {});
b.close();
model.kill();
await sleep(1500);
app.kill();
console.log(failed ? `\nFALLARON ${failed} pasos.` : '\nLa interfaz pasó todos los pasos.');
process.exit(failed ? 1 : 0);
