// Comportamiento mínimo del cliente. Todo funciona también sin JavaScript;
// htmx (hx-boost) hace las navegaciones parciales.
'use strict';

const money = n => 'G. ' + Math.abs(n).toLocaleString('es-PY');

let unsavedOrder = false;

// Cantidades sin guardar del editor de pedido: se conservan al buscar y al cambiar de página
// (sessionStorage), se envían como campos ocultos si su artículo no está a la vista
// y se suman con lo guardado en la franja del pedido.
const draftKey = form => 'mx-draft:' + new URL(form.action, location.href).pathname;
function readDraft(form) {
  try { return JSON.parse(sessionStorage.getItem(draftKey(form)) || '{}'); } catch { return {}; }
}
function writeDraft(form, draft) {
  if (Object.keys(draft).length) sessionStorage.setItem(draftKey(form), JSON.stringify(draft));
  else sessionStorage.removeItem(draftKey(form));
}

function renderOrder(form) {
  const savedEl = form.querySelector('[data-saved-lines]');
  if (!savedEl) return;
  const lines = new Map(JSON.parse(savedEl.dataset.savedLines || '[]').map(l => [String(l.id), { ...l }]));
  const draft = readDraft(form);
  // Una cantidad sin guardar cuyo punto de partida cambió (otro guardado) se descarta.
  for (const [id, entry] of Object.entries(draft)) {
    if ((lines.get(id)?.qty || 0) !== entry.orig) delete draft[id];
  }
  writeDraft(form, draft);
  const hidden = form.querySelector('[data-draft-inputs]');
  hidden.replaceChildren();
  for (const [id, entry] of Object.entries(draft)) {
    lines.set(id, { id, qty: entry.qty, name: entry.name, price: entry.price });
    const input = form.querySelector(`input[name="quantity[${id}]"]:not([type="hidden"])`);
    if (input) {
      if (Number(input.value) !== entry.qty) input.value = entry.qty;
    } else {
      const field = Object.assign(document.createElement('input'), { type: 'hidden', name: `quantity[${id}]`, value: entry.qty });
      hidden.append(field);
    }
  }
  const repeat = form.querySelector('.menu-repeat');
  if (repeat) repeat.hidden = Object.keys(draft).length > 0;
  form.querySelectorAll('[data-product-id]').forEach(card => {
    const input = card.querySelector('[data-price]');
    card.classList.toggle('has-qty', Boolean(input && Number(input.value) > 0));
  });
  const chosen = [...lines.values()].filter(l => l.qty > 0).sort((x, y) => x.name.localeCompare(y.name, 'es'));
  form.querySelector('[data-order-lines]').replaceChildren(...chosen.map(l => {
    const li = document.createElement('li');
    const qty = Object.assign(document.createElement('span'), { className: 'qty', textContent: l.qty + ' ×' });
    li.append(qty, ' ' + l.name);
    return li;
  }));
  const units = chosen.reduce((sum, l) => sum + l.qty, 0);
  const count = form.querySelector('[data-order-count]');
  if (count) {
    count.textContent = units === 1 ? '1 artículo' : units + ' artículos';
    count.hidden = units === 0;
  }
  // Sin pedido guardado y sin artículos elegidos no hay nada que guardar.
  const save = form.querySelector('button[name="save_destination"]');
  if (save) save.disabled = chosen.length === 0 && JSON.parse(savedEl.dataset.savedLines || '[]').length === 0;
  const output = form.querySelector('#order-total');
  const text = money(chosen.reduce((sum, l) => sum + l.qty * l.price, 0));
  if (output.textContent !== text) {
    output.textContent = text;
    output.classList.remove('tick');
    void output.offsetWidth; // reinicia la animación
    output.classList.add('tick');
  }
  unsavedOrder = Object.keys(draft).length > 0 || form.dataset.notesChanged === '1';
}

document.addEventListener('click', e => {
  const count = e.target.closest('[data-order-count]');
  if (!count) return;
  const open = count.getAttribute('aria-expanded') !== 'true';
  count.setAttribute('aria-expanded', String(open));
  count.closest('.editor-save')?.classList.toggle('expanded', open);
});

// Ventanas modales: un botón con data-modal-open abre el <dialog> con ese id.
document.addEventListener('click', e => {
  const opener = e.target.closest('[data-modal-open]');
  if (opener) {
    const dialog = document.getElementById(opener.dataset.modalOpen);
    if (!dialog?.showModal) return;
    dialog.showModal();
    dialog.querySelector('input:not([type="hidden"]), select, textarea')?.focus();
    return;
  }
  if (e.target.closest('[data-modal-close]')) {
    e.target.closest('dialog')?.close();
    return;
  }
  // Un clic en el fondo, fuera de la hoja, cierra la ventana.
  if (e.target instanceof HTMLDialogElement && e.target.classList.contains('modal')) {
    const r = e.target.getBoundingClientRect();
    if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) e.target.close();
  }
});

function rememberQuantity(input) {
  const form = input.form, card = input.closest('[data-product-id]');
  const draft = readDraft(form);
  const id = card.dataset.productId, orig = Number(input.dataset.originalQuantity || 0);
  const qty = Math.max(0, Math.min(999, Math.trunc(Number(input.value) || 0)));
  if (qty === orig) delete draft[id];
  else draft[id] = { qty, orig, price: Number(input.dataset.price), name: card.querySelector('.menu-name').textContent };
  writeDraft(form, draft);
  renderOrder(form);
}


// Formulario de pago: muestra el saldo que queda con el importe escrito.
const digits = value => Number(String(value || '').replace(/\D/g, '')) || 0;
function syncPaymentFields(root = document) {
  const forms = root.matches?.('form.payment-form') ? [root] : root.querySelectorAll('form.payment-form');
  forms.forEach(form => {
    const total = Number(form.dataset.total), paid = Number(form.dataset.paid);
    const mode = form.elements.payment_mode.value;
    const field = mode === 'add' ? form.elements.received : form.elements.paid_amount;
    const out = form.querySelector('.payment-after');
    if (!out) return;
    if (!field.value) { out.textContent = ''; return; }
    const after = mode === 'add' ? paid + digits(field.value) : digits(field.value);
    const balance = total - after;
    out.textContent = balance > 0 ? 'Queda ' + money(balance) + ' a cobrar' : balance < 0 ? 'Quedan ' + money(balance) + ' a devolver' : 'Queda saldado';
  });
}

// Altura de la barra superior (en celular es fija): la usan los saltos a #order-editor y el tutorial.
function measureRail() {
  const rail = document.querySelector('.rail');
  const sticky = rail && innerWidth < 900 && getComputedStyle(rail).position === 'sticky';
  document.documentElement.style.setProperty('--rail-h', (sticky ? rail.offsetHeight : 0) + 'px');
}

// Al llegar con un ancla (#order-editor), vuelve a ubicarla cuando cargan las fuentes y termina la transición.
function settleHash() {
  if (!location.hash) return;
  const target = document.getElementById(decodeURIComponent(location.hash.slice(1)));
  if (!target) return;
  const go = () => target.scrollIntoView({ block: 'start' });
  go();
  document.fonts?.ready.then(() => setTimeout(go, 50));
}

// Píldoras de categoría: marcan la categoría que está a la vista.
let sectionSpy;
function watchMenuSections() {
  sectionSpy?.disconnect();
  const nav = document.querySelector('.menu-sections');
  if (!nav || !('IntersectionObserver' in window)) return;
  const links = new Map([...nav.querySelectorAll('a')].map(a => [a.hash.slice(1), a]));
  const visible = new Set();
  sectionSpy = new IntersectionObserver(entries => {
    entries.forEach(e => e.isIntersecting ? visible.add(e.target.id) : visible.delete(e.target.id));
    const first = [...links.keys()].find(id => visible.has(id));
    links.forEach((a, id) => {
      if (id === first) {
        if (a.getAttribute('aria-current') !== 'true') {
          a.setAttribute('aria-current', 'true');
          a.scrollIntoView({ block: 'nearest', inline: 'nearest' });
        }
      } else a.removeAttribute('aria-current');
    });
  }, { rootMargin: '-35% 0px -55% 0px' });
  document.querySelectorAll('.menu-section').forEach(section => sectionSpy.observe(section));
}

function init(root) {
  measureRail();
  watchMenuSections();
  // La pestaña actual siempre a la vista cuando la fila se desplaza (celular).
  document.querySelector('.section-nav a[aria-current="page"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  document.querySelectorAll('.section-nav').forEach(markTabsOverflow);
  document.querySelectorAll('form.order-form').forEach(renderOrder);
  syncPaymentFields(root);
  settleHash();
}
addEventListener('resize', () => { measureRail(); document.querySelectorAll('.section-nav').forEach(markTabsOverflow); });

// Pestañas que no entran (celular): se desvanecen a la derecha hasta llegar al final.
function markTabsOverflow(nav) {
  nav.classList.toggle('overflows', nav.scrollWidth > nav.clientWidth + 1);
  nav.classList.toggle('at-end', nav.scrollLeft + nav.clientWidth >= nav.scrollWidth - 2);
}
document.addEventListener('scroll', event => {
  if (event.target.matches?.('.section-nav')) markTabsOverflow(event.target);
}, true);

// Botones − y + de la cantidad de un artículo.
document.addEventListener('click', event => {
  const button = event.target.closest('.stepper [data-step]');
  if (!button) return;
  const input = button.parentElement.querySelector('input[type="number"]');
  const min = Number(input.min || 0), max = Number(input.max || 999);
  const next = Math.min(max, Math.max(min, (Number(input.value) || 0) + Number(button.dataset.step)));
  if (next === Number(input.value)) return;
  input.value = next;
  input.dispatchEvent(new Event('input', { bubbles: true }));
  input.dispatchEvent(new Event('change', { bubbles: true }));
  const card = button.closest('[data-product-id]');
  if (card && !matchMedia('(prefers-reduced-motion: reduce)').matches) {
    card.classList.remove('bump');
    void card.offsetWidth;
    card.classList.add('bump');
  }
});

// Repetir el último pedido: carga sus cantidades como cambios sin guardar.
document.addEventListener('click', event => {
  const button = event.target.closest('[data-repeat]');
  if (!button) return;
  const form = button.form;
  const draft = readDraft(form);
  for (const line of JSON.parse(button.dataset.repeat)) {
    draft[String(line.id)] = { qty: line.qty, orig: 0, price: line.price, name: line.name };
  }
  writeDraft(form, draft);
  renderOrder(form);
  unsavedOrder = true;
  form.querySelector('.editor-save')?.scrollIntoView({ block: 'nearest', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
});

// Confirmación de acciones con consecuencias: un diálogo propio con el impacto y la acción nombrada.
document.addEventListener('click', event => {
  const button = event.target.closest('button[data-confirm]');
  if (!button) return;
  event.preventDefault();
  event.stopImmediatePropagation();
  const dialog = document.getElementById('confirm-dialog');
  if (!dialog?.showModal) {
    if (window.confirm(button.dataset.confirm)) button.form.requestSubmit(button);
    return;
  }
  dialog.querySelector('#confirm-text').textContent = button.dataset.confirm;
  const ok = dialog.querySelector('#confirm-ok');
  ok.textContent = button.textContent.trim();
  ok.className = button.classList.contains('danger') ? 'danger' : 'primary';
  dialog.returnValue = '';
  dialog.onclose = () => { if (dialog.returnValue === 'ok') button.form.requestSubmit(button); };
  dialog.showModal();
}, true);

document.addEventListener('change', event => {
  if (event.target.matches('.file-input')) {
    const name = event.target.files[0]?.name;
    const label = event.target.closest('.file-field')?.querySelector('[data-file-name]');
    if (label && name) label.textContent = name;
  }
});
document.addEventListener('input', event => {
  if (event.target.matches('form.order-form [data-price]')) rememberQuantity(event.target);
  if (event.target.matches('form.order-form textarea')) { event.target.form.dataset.notesChanged = '1'; unsavedOrder = true; }
  if (event.target.closest('form.payment-form')) syncPaymentFields(event.target.form);
});
// Importes con separador de miles al salir del campo (4000 → 4.000).
document.addEventListener('focusout', event => {
  if (!event.target.matches('input[data-amount]')) return;
  const digits = event.target.value.replace(/\D/g, '');
  if (digits) event.target.value = Number(digits).toLocaleString('es-PY');
});
document.addEventListener('submit', event => {
  if (event.target.matches('form.order-form')) { writeDraft(event.target, {}); unsavedOrder = false; }
});
window.addEventListener('beforeunload', event => {
  if (unsavedOrder) { event.preventDefault(); event.returnValue = ''; }
});

// Con cambios sin guardar, salir del editor navega sin htmx para que el navegador pida confirmación.
// Buscar y cambiar de página dentro del editor conserva las cantidades.
document.addEventListener('htmx:beforeRequest', event => {
  const config = event.detail.requestConfig;
  if (!unsavedOrder || !config?.boosted || config.verb !== 'get') return;
  if (new URL(config.path, location.href).pathname === location.pathname) return;
  event.preventDefault();
  window.location.assign(config.path);
});

// Barra de carga mientras hay pedidos al servidor en curso.
// Se sigue cada pedido hasta su fin (loadend llega también si se aborta o si el
// elemento que lo hizo ya no está en la página).
const pendingRequests = new Set();
function updateLoading() {
  document.documentElement.classList.toggle('is-loading', pendingRequests.size > 0);
}
document.addEventListener('htmx:beforeSend', event => {
  const xhr = event.detail.xhr;
  if (!xhr || pendingRequests.has(xhr)) return;
  pendingRequests.add(xhr);
  xhr.addEventListener('loadend', () => { pendingRequests.delete(xhr); updateLoading(); }, { once: true });
  updateLoading();
});
function clearLoading() { pendingRequests.clear(); updateLoading(); }
document.addEventListener('htmx:historyRestore', clearLoading);
window.addEventListener('pageshow', clearLoading);

// Vista ampliada de fotos.
document.addEventListener('click', event => {
  const dialog = document.getElementById('photo-preview');
  if (!dialog) return;
  const button = event.target.closest('[data-photo-preview]');
  if (button) {
    const image = document.getElementById('photo-preview-image');
    image.src = button.dataset.photoPreview;
    image.alt = button.dataset.photoTitle;
    document.getElementById('photo-preview-title').textContent = button.dataset.photoTitle;
    dialog.showModal();
    return;
  }
  if (event.target.closest('#photo-preview-close')) { dialog.close(); return; }
  if (event.target === dialog) {
    const rect = dialog.getBoundingClientRect();
    if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) dialog.close();
  }
});
document.addEventListener('close', event => {
  if (event.target.id === 'photo-preview') document.getElementById('photo-preview-image').removeAttribute('src');
}, true);

if (window.htmx) htmx.onLoad(root => { init(root); maybeStartTour(); }); else document.addEventListener('DOMContentLoaded', () => { init(document); maybeStartTour(); });

// Aplicación instalable: el service worker solo funciona en HTTPS o localhost.
// ---------- Avisos (Web Push) ----------
// El botón "Activar avisos" aparece solo donde el navegador puede recibirlos
// (en iPhone y iPad, con la aplicación instalada en la pantalla de inicio).
const pushKey = document.querySelector('meta[name="push-key"]')?.content;
const pushSupported = Boolean(pushKey) && window.isSecureContext && 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;

function keyBytes(text) {
  const b64 = text.replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(b64 + '==='.slice((b64.length + 3) % 4));
  return Uint8Array.from(raw, c => c.charCodeAt(0));
}

function sameKey(buffer) {
  if (!buffer) return false;
  const a = new Uint8Array(buffer);
  const b = keyBytes(pushKey);
  return a.length === b.length && a.every((v, i) => v === b[i]);
}

async function pushPost(path, body) {
  const token = JSON.parse(document.body.getAttribute('hx-headers') || '{}')['X-CSRF-Token'] || '';
  const res = await fetch(path, { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': token }, body: JSON.stringify(body) });
  if (!res.ok) throw new Error('avisos ' + res.status);
}

async function subscribePush(registration) {
  const sub = await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(pushKey) });
  await pushPost('/avisos', sub.toJSON());
  return sub;
}

function showPushState(on) {
  document.querySelectorAll('[data-push-toggle]').forEach(button => {
    button.hidden = !on && Notification.permission === 'denied';
    button.textContent = on ? 'Desactivar avisos' : 'Activar avisos';
    button.setAttribute('aria-pressed', String(on));
  });
}

async function syncPush() {
  if (!pushSupported) return;
  const registration = await navigator.serviceWorker.ready;
  let sub = await registration.pushManager.getSubscription();
  if (sub && Notification.permission === 'granted') {
    // La clave del servidor cambió: se renueva la suscripción.
    if (!sameKey(sub.options?.applicationServerKey)) {
      await sub.unsubscribe();
      sub = await subscribePush(registration).catch(() => null);
    } else {
      // Una vez por persona y pestaña, el servidor confirma a quién pertenece este dispositivo.
      const mark = 'mx-push:' + (document.querySelector('.rail-user')?.textContent || '');
      if (!sessionStorage.getItem(mark)) {
        await pushPost('/avisos', sub.toJSON()).then(() => sessionStorage.setItem(mark, '1')).catch(() => {});
      }
    }
  }
  showPushState(Boolean(sub) && Notification.permission === 'granted');
}

document.addEventListener('click', event => {
  const button = event.target.closest('[data-push-toggle]');
  if (!button || !pushSupported) return;
  const turnOff = button.getAttribute('aria-pressed') === 'true';
  // El permiso se pide dentro del mismo toque (Safari lo exige).
  const permission = turnOff ? Promise.resolve('granted') : Notification.requestPermission();
  button.disabled = true;
  permission.then(async result => {
    if (result !== 'granted') return;
    const registration = await navigator.serviceWorker.ready;
    const sub = await registration.pushManager.getSubscription();
    if (turnOff) {
      if (sub) {
        await pushPost('/avisos/quitar', { endpoint: sub.endpoint }).catch(() => {});
        await sub.unsubscribe();
      }
    } else {
      if (sub) await sub.unsubscribe();
      await subscribePush(registration);
    }
  }).catch(() => {}).finally(() => {
    button.disabled = false;
    syncPush().catch(() => {});
  });
});

if (pushSupported) window.addEventListener('load', () => { syncPush().catch(() => {}); });

// ---------- Instalar la aplicación ----------
// Chrome, Edge y Android ofrecen instalarla; el botón aparece solo entonces.
let installPrompt = null;
function showInstall(on) {
  document.querySelectorAll('[data-install]').forEach(button => { button.hidden = !on; });
}
window.addEventListener('beforeinstallprompt', event => {
  event.preventDefault();
  installPrompt = event;
  showInstall(true);
});
window.addEventListener('appinstalled', () => { installPrompt = null; showInstall(false); });
document.addEventListener('click', event => {
  if (!event.target.closest('[data-install]') || !installPrompt) return;
  const prompt = installPrompt;
  installPrompt = null;
  showInstall(false);
  prompt.prompt().catch(() => {});
});
document.addEventListener('htmx:afterSettle', () => showInstall(Boolean(installPrompt)));

if ('serviceWorker' in navigator && window.isSecureContext) {
  window.addEventListener('load', () => navigator.serviceWorker.register('/sw.js').catch(() => {}));
}

// ---------- Tutorial de primera visita ----------
// Cada recorrido se muestra una vez por dispositivo; "Ver tutorial" lo repite.
const tour = { steps: [], index: 0, id: '', lastFocus: null };

function visibleTarget(name) {
  if (!name) return null;
  // Puede haber copias (menú de escritorio y de celular): vale la que está a la vista.
  return Array.from(document.querySelectorAll('[data-tour="' + name + '"]')).find(el => {
    const rect = el.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  }) || null;
}

function maybeStartTour() {
  const template = document.querySelector('template[data-tour-auto]');
  if (!template) return;
  const params = new URLSearchParams(location.search);
  const forced = params.has('tutorial');
  if (forced) {
    params.delete('tutorial');
    history.replaceState(null, '', location.pathname + (params.size ? '?' + params : ''));
  }
  let seen = false;
  try { seen = localStorage.getItem('meriendax.' + template.id) === 'visto'; } catch (e) { /* sin almacenamiento */ }
  if (seen && !forced) return;
  startTour(template);
}

function startTour(template) {
  tour.id = template.id;
  tour.steps = Array.from(template.content.querySelectorAll('[data-step]'));
  tour.index = 0;
  tour.lastFocus = document.activeElement;
  const root = document.getElementById('tour');
  if (!root || !tour.steps.length) return;
  root.hidden = false;
  document.body.classList.add('touring');
  showStep();
}

function showStep() {
  const root = document.getElementById('tour');
  const step = tour.steps[tour.index];
  const card = root.querySelector('.tour-card');
  const ring = root.querySelector('.tour-ring');
  root.querySelector('.tour-body').replaceChildren(...Array.from(step.cloneNode(true).childNodes));
  root.querySelector('.tour-body h2')?.setAttribute('id', 'tour-title');
  root.querySelector('.tour-count').textContent = tour.steps.length > 1 ? (tour.index + 1) + ' de ' + tour.steps.length : '';
  root.querySelector('[data-tour-prev]').hidden = tour.index === 0;
  const last = tour.index === tour.steps.length - 1;
  root.querySelector('[data-tour-next]').textContent = last ? 'Empezar' : 'Siguiente';
  root.querySelector('[data-tour-skip]').hidden = last;

  // Si el destino está oculto (en celular, dentro del menú), se señala el botón Menú.
  const target = visibleTarget(step.dataset.target) || visibleTarget(step.dataset.fallback);
  card.classList.remove('is-floating', 'at-top');
  if (!target) {
    ring.classList.remove('is-on');
    card.style.top = card.style.left = '';
    card.focus({ preventScroll: true });
    return;
  }
  const mobile = innerWidth < 700;
  // En celular la tarjeta ocupa el borde inferior: lo señalado se ubica arriba, debajo de la barra.
  target.scrollIntoView({ block: mobile ? 'start' : 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  const place = () => {
    const r = target.getBoundingClientRect();
    const pad = 8;
    const railH = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--rail-h')) || 0;
    // El anillo se recorta a la parte visible, sin pasar debajo de la barra fija.
    const top = Math.max(r.top - pad, railH + 4);
    const bottom = Math.min(r.bottom + pad, innerHeight - 4);
    ring.classList.add('is-on');
    ring.style.top = top + 'px';
    ring.style.left = (r.left - pad) + 'px';
    ring.style.width = (r.width + pad * 2) + 'px';
    ring.style.height = Math.max(0, bottom - top) + 'px';
    if (mobile) {
      card.style.top = card.style.left = '';
      card.classList.remove('at-top');
      // La tarjeta va abajo o arriba, donde tape menos de lo señalado.
      const ch = card.offsetHeight;
      const coverBottom = Math.max(0, Math.min(r.bottom, innerHeight) - (innerHeight - ch - 16));
      const coverTop = Math.max(0, (railH + 12 + ch) - Math.max(r.top, railH));
      if (coverBottom > coverTop) card.classList.add('at-top');
      return;
    }
    card.classList.add('is-floating');
    const cw = card.offsetWidth, ch = card.offsetHeight;
    const below = r.bottom + pad + 14;
    const cardTop = below + ch < innerHeight ? below : Math.max(12, r.top - pad - 14 - ch);
    card.style.top = cardTop + 'px';
    card.style.left = Math.min(Math.max(12, r.left), innerWidth - cw - 12) + 'px';
  };
  place();
  setTimeout(place, 350);
  card.focus({ preventScroll: true });
}

function endTour() {
  const root = document.getElementById('tour');
  if (!root || root.hidden) return;
  try { localStorage.setItem('meriendax.' + tour.id, 'visto'); } catch (e) { /* sin almacenamiento */ }
  root.hidden = true;
  document.body.classList.remove('touring');
  tour.lastFocus?.focus?.({ preventScroll: true });
}

document.addEventListener('click', event => {
  if (event.target.closest('[data-tour-next]')) {
    if (tour.index < tour.steps.length - 1) { tour.index++; showStep(); } else endTour();
  } else if (event.target.closest('[data-tour-prev]')) {
    if (tour.index > 0) { tour.index--; showStep(); }
  } else if (event.target.closest('[data-tour-skip]')) {
    endTour();
  }
});
document.addEventListener('keydown', event => {
  const root = document.getElementById('tour');
  if (!root || root.hidden) return;
  if (event.key === 'Escape') endTour();
  if (event.key === 'ArrowRight') root.querySelector('[data-tour-next]').click();
  if (event.key === 'ArrowLeft' && tour.index > 0) root.querySelector('[data-tour-prev]').click();
  if (event.key === 'Tab') {
    const focusables = Array.from(root.querySelectorAll('button:not([hidden])'));
    const first = focusables[0], last = focusables[focusables.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
  }
});
addEventListener('resize', () => { const root = document.getElementById('tour'); if (root && !root.hidden) showStep(); });
