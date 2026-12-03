import { spawn, execFileSync } from 'node:child_process';
import { mkdirSync, createWriteStream } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import net from 'node:net';
import { randomUUID } from 'node:crypto';

const project = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const data = path.join(project, 'build', 'search-browser-' + randomUUID().slice(0, 8));
mkdirSync(data, { recursive: true });
const php = path.join(project, 'build/php/php.exe');
const phpArgs = ['-n', '-d', 'extension_dir=' + path.join(project, 'build/php/ext'), '-d', 'extension=pdo_sqlite'];
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
async function port() {
  const server = net.createServer();
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const number = server.address().port;
  await new Promise(resolve => server.close(resolve));
  return number;
}
async function until(probe, message) {
  for (let i = 0; i < 120; i++) { if (await probe()) return; await delay(50); }
  throw new Error('Timeout: ' + message);
}
function check(value, message) { if (!value) throw new Error(message); console.log('OK: ' + message); }
const httpPort = await port(), debugPort = await port();
const url = 'http://127.0.0.1:' + httpPort;
const server = spawn(php, [...phpArgs, '-S', '127.0.0.1:' + httpPort, '-t', project, path.join(project, 'router.php')], {
  env: { ...process.env, MERIENDAX_DATA_DIR: data }, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe']
});
const log = createWriteStream(path.join(data, 'server.log'));
server.stdout.pipe(log); server.stderr.pipe(log);
let browser, socket;
try {
  await until(async () => { try { return (await fetch(url)).ok; } catch { return false; } }, 'servidor PHP');
  console.log(execFileSync(php, [...phpArgs, path.join(project, 'tests/search.php'), url, data], { encoding: 'utf8', windowsHide: true }));
  browser = spawn('C:/Program Files/Google/Chrome/Application/chrome.exe', [
    '--headless=new', '--disable-gpu', '--no-first-run', '--no-default-browser-check', '--disable-extensions',
    '--user-data-dir=' + path.join(data, 'browser'), '--remote-debugging-address=127.0.0.1',
    '--remote-debugging-port=' + debugPort, '--window-size=1280,900', 'about:blank'
  ], { windowsHide: true, stdio: 'ignore' });
  let page;
  await until(async () => {
    try { page = (await (await fetch('http://127.0.0.1:' + debugPort + '/json/list')).json()).find(p => p.type === 'page'); return Boolean(page); }
    catch { return false; }
  }, 'Chrome');
  socket = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { socket.addEventListener('open', resolve, { once: true }); socket.addEventListener('error', reject, { once: true }); });
  let sequence = 0;
  const pending = new Map(), requests = [], errors = [];
  socket.addEventListener('message', event => {
    const msg = JSON.parse(event.data);
    if (msg.id) { const job = pending.get(msg.id); if (job) { pending.delete(msg.id); msg.error ? job.reject(msg.error) : job.resolve(msg.result); } }
    if (msg.method === 'Network.requestWillBeSent' && msg.params.request.url.startsWith(url)) requests.push(msg.params.request.url);
    if (msg.method === 'Runtime.exceptionThrown') errors.push(msg.params.exceptionDetails.text);
  });
  const cdp = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++sequence; pending.set(id, { resolve, reject }); socket.send(JSON.stringify({ id, method, params }));
  });
  const evaluate = async expression => {
    const result = await cdp('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
    if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
    return result.result.value;
  };
  const navigate = async route => {
    await cdp('Page.navigate', { url: url + route });
    await until(() => evaluate('document.readyState === "complete" && !!document.querySelector("main")'), route);
    await delay(100);
  };
  const type = async value => {
    await evaluate('document.querySelector("input[name=q]").focus(); document.querySelector("input[name=q]").value=""; document.querySelector("input[name=q]").dispatchEvent(new Event("input",{bubbles:true}));');
    await cdp('Input.insertText', { text: value });
  };
  const qIs = q => evaluate('new URL(location.href).searchParams.get("q") === ' + JSON.stringify(q));
  const queryRequests = () => requests.filter(r => new URL(r).searchParams.has('q')).length;
  await cdp('Page.enable'); await cdp('Runtime.enable'); await cdp('Network.enable');
  await navigate('/');
  check(await evaluate('!!document.querySelector("input[name=guest_name]") && !document.querySelector("input[name=password]")'), 'Entrada pública permite pedir sin login');
  await type('%acai%fruta%'); await until(() => qIs('%acai%fruta%'), 'búsqueda pública');
  await evaluate('document.querySelector("[data-photo-preview]").click()');
  await until(() => evaluate('document.querySelector("#photo-preview-image").naturalWidth > 0'), 'foto pública');
  check(await evaluate('document.querySelector("#photo-preview").open'), 'Miniatura y previsualización sin sesión');
  await evaluate('document.querySelector("#photo-preview-close").click()');
  await navigate('/?page=login');
  await evaluate('document.querySelector("input[name=name]").value="Encargado"; document.querySelector("input[name=password]").value="busquedaSegura123"; document.querySelector("input[name=name]").form.requestSubmit();');
  await until(() => evaluate('!!document.querySelector("header form input[value=logout]")'), 'login');
  await navigate('/?page=add-person&round=1&p=9');
  await evaluate('window.searchTestToken="persistente"');
  check(await evaluate('!document.querySelector(".search-status")'), 'No muestra una leyenda sobre búsqueda automática');
  await type('j'); await until(() => qIs('j'), 'búsqueda con un carácter');
  check(true, 'Busca automáticamente desde el primer carácter');
  await cdp('Input.insertText', { text: 'o' }); await until(() => qIs('jo'), 'búsqueda con dos caracteres');
  check(await evaluate('!document.querySelector(".search-status") || getComputedStyle(document.querySelector(".search-status")).display==="none"'), 'La búsqueda no deja una leyenda permanente');
  await cdp('Input.insertText', { text: 'e' });
  await until(() => qIs('joe'), 'búsqueda después de otro cambio');
  check(await evaluate('document.activeElement.name === "q" && document.activeElement.value === "joe" && window.searchTestToken === "persistente"'), 'Actualiza resultados sin recargar ni perder el foco');
  check(await evaluate('!new URL(location.href).searchParams.has("p") && document.querySelector("table tbody").textContent.includes("Jo el Pérez")'), 'Reinicia la paginación y busca en todos los resultados');
  let baseline = queryRequests();
  await type('j');
  for (const text of ['o', 'e', 'l', 'p']) { await delay(30); await cdp('Input.insertText', { text }); }
  await until(() => qIs('joelp'), 'debounce');
  check(queryRequests() === baseline + 1, 'Agrupa la escritura rápida en una sola consulta');
  await type('j o e l'); await until(() => qIs('j o e l'), 'espacios');
  check(await evaluate('document.querySelector("table tbody").textContent.includes("Jo el Pérez")'), 'El navegador muestra coincidencias ignorando espacios');
  await evaluate('window.originalFetch=window.fetch; window.fetch=async (...args)=>{const response=await window.originalFetch(...args);if(new URL(args[0]).searchParams.get("q")==="joel")await new Promise(r=>setTimeout(r,800));return response;};');
  await type('joel'); await delay(450); await type('zzzz');
  await until(() => qIs('zzzz'), 'respuesta más reciente'); await delay(900);
  check(await qIs('zzzz'), 'Una respuesta atrasada no reemplaza la búsqueda más reciente');
  await evaluate('window.fetch=window.originalFetch');
  await type(''); await until(() => qIs(null), 'limpiar');
  check(await evaluate('document.querySelector("table tbody").textContent.includes("O\u0027Connor")'), 'Vaciar el buscador restaura el listado');
  await evaluate('document.querySelector("input[name=q]").value="jo";document.querySelector("input[name=q]").form.requestSubmit()');
  await until(() => qIs('jo'), 'búsqueda manual');
  check(true, 'El botón Buscar sigue funcionando');
  await navigate('/?page=history&status=open'); await type('cocololi'); await until(() => qIs('cocololi'), 'historial');
  check(await evaluate('new URL(location.href).searchParams.get("status")==="open" && document.querySelector("select[name=status]").value==="open"'), 'Conserva los demás filtros de la pantalla');
  await navigate('/?page=edit&round=1&edit=2'); await type('acai'); await until(() => qIs('acai'), 'artículos');
  await type('%acai%fruta%'); await until(() => qIs('%acai%fruta%'), 'fragmentos con comodines');
  check(await evaluate('document.querySelector("#article-list").textContent.includes("Açaí con frutas") && document.querySelector("#article-list").textContent.includes("Açaí de fruta")'), 'El buscador automático envía porcentajes y muestra las coincidencias');
  await evaluate('document.querySelector("[data-photo-preview]").click()');
  check(await evaluate('document.querySelector("#photo-preview").open'), 'La miniatura sigue abriendo la foto tras buscar');
  await evaluate('document.querySelector("#photo-preview-close").click();const qty=document.querySelector("[data-price]");qty.value="4";qty.dispatchEvent(new Event("input",{bubbles:true}));');
  check(await evaluate('document.querySelector("#order-total").textContent.includes("20.000")'), 'Las cantidades y el total siguen funcionando después de filtrar');
  baseline = queryRequests(); await type('otro'); await delay(700);
  check(queryRequests() === baseline && await evaluate('document.querySelector("[data-price]").value==="4" && document.querySelector(".search-status").textContent.includes("Guardá")'), 'No descarta cantidades pendientes ni lanza búsquedas mientras hay cambios sin guardar');
  await evaluate('document.querySelector(".order-form").requestSubmit()');
  await until(() => evaluate('!document.querySelector("form[data-search-dirty]") && document.querySelector("[data-price]")?.dataset.originalQuantity==="4"'), 'guardar cantidades');
  await navigate('/?page=order&round=1');
  await evaluate('Array.from(document.querySelectorAll("form")).find(f=>f.querySelector("input[name=action]")?.value==="close").requestSubmit()');
  await until(() => evaluate('document.querySelector(".round-heading .badge")?.textContent==="Cerrado"'), 'cerrar recepción');
  check(await evaluate('!!document.querySelector("form.payment-form")'), 'El control de pagos permanece disponible después de cerrar');
  await evaluate('(()=>{const f=document.querySelector("form.payment-form");f.querySelector("input[name=paid_amount]").value="";const mode=f.querySelector("select[name=payment_mode]");mode.value="paid";mode.dispatchEvent(new Event("change",{bubbles:true}));})()');
  check(await evaluate('document.querySelector("form.payment-form input[name=paid_amount]").disabled && document.querySelector("form.payment-form").checkValidity()'), 'Marcar pagado no exige completar un importe manual');
  await evaluate('document.querySelector("form.payment-form").requestSubmit()');
  await until(() => evaluate('document.querySelector("form.payment-form input[name=paid_amount]")?.value==="20000"'), 'pago total desde pedido cerrado');
  check(await evaluate('document.querySelector("form.payment-form").closest("tr").textContent.includes("Pagado")'), 'El navegador permite marcar pagado el pedido cerrado');
  await evaluate('(()=>{const f=document.querySelector("form.payment-form");const mode=f.querySelector("select[name=payment_mode]");mode.value="pending";mode.dispatchEvent(new Event("change",{bubbles:true}));f.requestSubmit()})()');
  await until(() => evaluate('document.querySelector("form.payment-form input[name=paid_amount]")?.value==="0"'), 'volver a pendiente desde pedido cerrado');
  check(await evaluate('document.querySelector(".round-heading .badge").textContent==="Cerrado"'), 'Cambiar el estado del pago no reabre el pedido');
  check(errors.length === 0, 'No hay excepciones JavaScript');
  console.log('Pruebas de navegador completadas: ' + data);
} finally {
  socket?.close(); browser?.kill(); server.kill(); log.end();
}
