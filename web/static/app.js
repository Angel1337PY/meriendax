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
// Importe en guaraníes: "4000" o "4.000", sin signo ni decimales. NaN si no es válido.
const amountPattern = /^(?:[0-9]+|[0-9]{1,3}(?:\.[0-9]{3})+)$/;
function parseAmount(value) {
  const text = String(value || '').trim();
  return amountPattern.test(text) ? Number(text.replace(/\./g, '')) : NaN;
}
function syncPaymentFields(root = document) {
  const forms = root.matches?.('form.payment-form') ? [root] : root.querySelectorAll('form.payment-form');
  forms.forEach(form => {
    const total = Number(form.dataset.total), paid = Number(form.dataset.paid);
    const mode = form.elements.payment_mode.value;
    const field = mode === 'add' ? form.elements.received : form.elements.paid_amount;
    const out = form.querySelector('.payment-after');
    if (!out) return;
    const amount = parseAmount(field.value);
    if (Number.isNaN(amount)) { out.textContent = ''; return; }
    const after = mode === 'add' ? paid + amount : amount;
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

// Token CSRF de la pantalla actual. Está en .shell porque htmx reemplaza el contenido del body
// (no sus atributos): así se actualiza al ingresar o salir sin recargar.
function csrfToken() {
  return document.querySelector('.shell[data-csrf]')?.dataset.csrf || '';
}
document.addEventListener('htmx:configRequest', event => {
  event.detail.headers['X-CSRF-Token'] = csrfToken();
});

function init(root) {
  measureRail();
  watchMenuSections();
  // La pestaña actual siempre a la vista cuando la fila se desplaza (celular).
  document.querySelector('.section-nav a[aria-current="page"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  document.querySelectorAll('.section-nav').forEach(markTabsOverflow);
  document.querySelectorAll('form.order-form').forEach(renderOrder);
  syncPaymentFields(root);
  enhanceLists(root);
  settleHash();
}
addEventListener('resize', () => { measureRail(); document.querySelectorAll('.section-nav').forEach(markTabsOverflow); });

// ---------- Listas desplegables propias ----------
// Reemplazan la vista de <select> y de <input list> (sugerencias); el control original
// sigue en el formulario con el valor elegido.
let pickerSeq = 0;
const foldText = text => text.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();

function enhanceLists(root) {
  const scope = root && root.querySelectorAll ? root : document;
  const found = [...scope.querySelectorAll('select:not([multiple]):not([data-picker]), input[list]:not([data-picker])')];
  if (scope.matches?.('select:not([multiple]), input[list]')) found.push(scope);
  found.forEach(control => (control.tagName === 'SELECT' ? pickerForSelect : pickerForInput)(control));
}

function labelText(control) {
  const label = control.closest('label');
  if (!label) return control.getAttribute('aria-label') || '';
  return [...label.childNodes].filter(n => n.nodeType === Node.TEXT_NODE).map(n => n.textContent).join(' ').trim();
}

function pickerShell(control) {
  control.dataset.picker = '';
  const wrap = document.createElement('div');
  wrap.className = 'picker';
  control.before(wrap);
  wrap.append(control);
  const list = document.createElement('ul');
  list.className = 'picker-list';
  list.id = 'picker-list-' + (++pickerSeq);
  list.setAttribute('role', 'listbox');
  list.hidden = true;
  wrap.append(list);
  // El foco se queda en el control mientras se elige con el mouse o el dedo.
  list.addEventListener('mousedown', event => event.preventDefault());
  return { wrap, list };
}

function fillList(list, items, selected) {
  list.replaceChildren(...items.map((item, i) => {
    const li = document.createElement('li');
    li.id = list.id + '-' + i;
    li.setAttribute('role', 'option');
    li.dataset.value = item.value;
    li.textContent = item.label;
    li.setAttribute('aria-selected', String(item.value === selected));
    return li;
  }));
}

function placeList(wrap, list) {
  wrap.classList.remove('up');
  const box = wrap.getBoundingClientRect();
  const below = window.innerHeight - box.bottom;
  if (below < Math.min(list.scrollHeight, 256) + 12 && box.top > below) wrap.classList.add('up');
}

function setActive(list, control, index) {
  const options = [...list.children];
  options.forEach((o, i) => o.classList.toggle('active', i === index));
  const active = options[index];
  if (active) {
    control.setAttribute('aria-activedescendant', active.id);
    active.scrollIntoView({ block: 'nearest' });
  } else {
    control.removeAttribute('aria-activedescendant');
  }
}

function activeIndex(list) {
  return [...list.children].findIndex(o => o.classList.contains('active'));
}

function openList(wrap, list, control) {
  if (!list.children.length) { closeList(wrap, list, control); return; }
  list.hidden = false;
  wrap.classList.add('open');
  control.setAttribute('aria-expanded', 'true');
  placeList(wrap, list);
}

function closeList(wrap, list, control) {
  list.hidden = true;
  wrap.classList.remove('open', 'up');
  control.setAttribute('aria-expanded', 'false');
  control.removeAttribute('aria-activedescendant');
}

function moveActive(list, control, key) {
  const count = list.children.length;
  if (!count) return;
  let index = activeIndex(list);
  if (key === 'ArrowDown') index = index < 0 ? 0 : Math.min(count - 1, index + 1);
  else if (key === 'ArrowUp') index = index < 0 ? count - 1 : Math.max(0, index - 1);
  else if (key === 'Home') index = 0;
  else if (key === 'End') index = count - 1;
  else if (key === 'PageDown') index = Math.min(count - 1, Math.max(0, index) + 5);
  else if (key === 'PageUp') index = Math.max(0, index - 5);
  setActive(list, control, index);
}

function pickerForSelect(select) {
  const { wrap, list } = pickerShell(select);
  wrap.classList.add('picker-select');
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'picker-button';
  button.setAttribute('role', 'combobox');
  button.setAttribute('aria-haspopup', 'listbox');
  button.setAttribute('aria-controls', list.id);
  button.setAttribute('aria-expanded', 'false');
  button.setAttribute('aria-label', labelText(select));
  button.disabled = select.disabled;
  select.before(button);
  select.classList.add('picker-native');
  select.tabIndex = -1;
  select.setAttribute('aria-hidden', 'true');
  const items = () => [...select.options].map(o => ({ value: o.value, label: o.textContent.trim() }));
  const sync = () => { button.textContent = select.selectedOptions[0]?.textContent.trim() || ''; };
  sync();
  select.addEventListener('change', sync);
  const open = () => {
    fillList(list, items(), select.value);
    openList(wrap, list, button);
    setActive(list, button, Math.max(0, select.selectedIndex));
  };
  const close = () => closeList(wrap, list, button);
  const choose = index => {
    const option = list.children[index];
    close();
    if (!option || option.dataset.value === select.value) return;
    select.value = option.dataset.value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
    select.dispatchEvent(new Event('input', { bubbles: true }));
  };
  let typed = '', typedAt = 0;
  button.addEventListener('click', () => (list.hidden ? open() : close()));
  button.addEventListener('blur', close);
  button.addEventListener('keydown', event => {
    const key = event.key;
    if (list.hidden) {
      if (['ArrowDown', 'ArrowUp', 'Enter', ' ', 'Home', 'End'].includes(key)) { event.preventDefault(); open(); if (key === 'Home' || key === 'End') moveActive(list, button, key); }
      return;
    }
    if (['ArrowDown', 'ArrowUp', 'Home', 'End', 'PageDown', 'PageUp'].includes(key)) { event.preventDefault(); moveActive(list, button, key); }
    else if (key === 'Enter' || key === ' ') { event.preventDefault(); choose(activeIndex(list)); }
    else if (key === 'Escape') { event.preventDefault(); close(); }
    else if (key === 'Tab') choose(activeIndex(list));
    else if (key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
      // Escribir salta a la opción que empieza con esas letras.
      typed = (Date.now() - typedAt > 700 ? '' : typed) + foldText(key);
      typedAt = Date.now();
      const index = [...list.children].findIndex(o => foldText(o.textContent).startsWith(typed));
      if (index >= 0) setActive(list, button, index);
    }
  });
  list.addEventListener('click', event => {
    const option = event.target.closest('[role="option"]');
    if (option) choose([...list.children].indexOf(option));
  });
}

function pickerForInput(input) {
  const source = document.getElementById(input.getAttribute('list'));
  const values = source ? [...source.options].map(o => o.value).filter(Boolean) : [];
  input.removeAttribute('list');
  const { wrap, list } = pickerShell(input);
  wrap.classList.add('picker-input');
  input.setAttribute('role', 'combobox');
  input.setAttribute('aria-autocomplete', 'list');
  input.setAttribute('aria-controls', list.id);
  input.setAttribute('aria-expanded', 'false');
  input.autocomplete = 'off';
  const toggle = document.createElement('button');
  toggle.type = 'button';
  toggle.className = 'picker-toggle';
  toggle.tabIndex = -1;
  toggle.setAttribute('aria-hidden', 'true');
  input.after(toggle);
  const show = all => {
    const text = foldText(input.value.trim());
    const matches = values.filter(v => all || !text || foldText(v).includes(text));
    fillList(list, matches.map(v => ({ value: v, label: v })), input.value.trim());
    openList(wrap, list, input);
  };
  const close = () => closeList(wrap, list, input);
  const choose = index => {
    const option = list.children[index];
    close();
    if (!option) return;
    input.value = option.dataset.value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.dispatchEvent(new Event('change', { bubbles: true }));
  };
  input.addEventListener('input', event => { if (event.isTrusted) show(false); });
  input.addEventListener('click', () => { if (list.hidden) show(true); });
  input.addEventListener('blur', close);
  toggle.addEventListener('mousedown', event => event.preventDefault());
  toggle.addEventListener('click', () => { if (list.hidden) { input.focus(); show(true); } else close(); });
  input.addEventListener('keydown', event => {
    const key = event.key;
    if (list.hidden) {
      if (key === 'ArrowDown' || key === 'ArrowUp') { event.preventDefault(); show(true); moveActive(list, input, key); }
      return;
    }
    if (['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp'].includes(key)) { event.preventDefault(); moveActive(list, input, key); }
    else if (key === 'Enter' && activeIndex(list) >= 0) { event.preventDefault(); choose(activeIndex(list)); }
    else if (key === 'Escape') { event.preventDefault(); close(); }
  });
  list.addEventListener('click', event => {
    const option = event.target.closest('[role="option"]');
    if (option) choose([...list.children].indexOf(option));
  });
}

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
// Importes: se avisa mientras se escribe si el valor no sirve, y al salir del campo se agrega
// el separador de miles (4000 → 4.000). Un valor inválido (-500, 4,5) queda como está.
function checkAmount(input) {
  const text = input.value.trim();
  let message = '';
  if (text && Number.isNaN(parseAmount(text))) {
    message = text.startsWith('-') ? 'El importe no puede ser negativo.' : 'Ingresá un importe en guaraníes, sin decimales (por ejemplo, 15.000).';
  }
  input.setCustomValidity(message);
}
document.addEventListener('input', event => {
  if (event.target.matches('input[data-amount]')) checkAmount(event.target);
});
document.addEventListener('focusout', event => {
  if (!event.target.matches('input[data-amount]')) return;
  const amount = parseAmount(event.target.value);
  if (!Number.isNaN(amount)) event.target.value = amount.toLocaleString('es-PY');
  checkAmount(event.target);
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
  const token = csrfToken();
  const res = await fetch(path, { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': token }, body: JSON.stringify(body) });
  if (!res.ok) throw new Error('avisos ' + res.status);
}

async function subscribePush(registration) {
  const sub = await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(pushKey) });
  await pushPost('/avisos', sub.toJSON());
  return sub;
}

let pushOn = false;
function showPushState(on) {
  pushOn = on;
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

// ---------- Ingreso con huella (llaves de acceso) ----------
// Los botones aparecen solo si el dispositivo tiene huella, rostro o PIN para WebAuthn.
const b64url = {
  encode(buffer) {
    return btoa(String.fromCharCode(...new Uint8Array(buffer))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  },
  decode(text) { return keyBytes(text); },
};

async function passkeyPost(path, body) {
  const res = await fetch(path, { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken() }, body: JSON.stringify(body || {}) });
  const type = res.headers.get('Content-Type') || '';
  if (!type.includes('application/json')) { location.reload(); throw new Error('huella ' + res.status); }
  return res.json();
}

function follow(data) {
  if (data && data.redirect) { location.assign(data.redirect); return true; }
  return false;
}

let passkeyReady = null;
function passkeySupported() {
  if (!passkeyReady) {
    passkeyReady = window.isSecureContext && window.PublicKeyCredential && PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable
      ? PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable().catch(() => false)
      : Promise.resolve(false);
  }
  return passkeyReady;
}

function showPasskeyButtons() {
  passkeySupported().then(on => {
    if (!on) return;
    document.querySelectorAll('[data-passkey-login], [data-passkey-add], [data-passkey-section]').forEach(el => { el.hidden = false; });
  });
}

async function passkeyLogin() {
  const options = await passkeyPost('/ingresar/huella/opciones');
  if (follow(options)) return;
  const credential = await navigator.credentials.get({ publicKey: {
    challenge: b64url.decode(options.challenge), rpId: options.rpId, timeout: options.timeout, userVerification: 'required', allowCredentials: [],
  } });
  const r = credential.response;
  follow(await passkeyPost('/ingresar/huella', {
    id: b64url.encode(credential.rawId),
    clientDataJSON: b64url.encode(r.clientDataJSON),
    authenticatorData: b64url.encode(r.authenticatorData),
    signature: b64url.encode(r.signature),
    userHandle: r.userHandle ? b64url.encode(r.userHandle) : '',
  }));
}

async function passkeyAdd() {
  const options = await passkeyPost('/cuenta/huellas/opciones');
  if (follow(options)) return;
  const credential = await navigator.credentials.create({ publicKey: {
    challenge: b64url.decode(options.challenge),
    rp: { id: options.rpId, name: 'MeriendaX' },
    user: { id: b64url.decode(options.user.id), name: options.user.name, displayName: options.user.name },
    pubKeyCredParams: [{ type: 'public-key', alg: -7 }, { type: 'public-key', alg: -257 }],
    authenticatorSelection: { authenticatorAttachment: 'platform', residentKey: 'required', requireResidentKey: true, userVerification: 'required' },
    excludeCredentials: options.exclude.map(id => ({ type: 'public-key', id: b64url.decode(id) })),
    attestation: 'none',
    timeout: options.timeout,
  } });
  const r = credential.response;
  follow(await passkeyPost('/cuenta/huellas', {
    id: b64url.encode(credential.rawId),
    clientDataJSON: b64url.encode(r.clientDataJSON),
    attestationObject: b64url.encode(r.attestationObject),
  }));
}

document.addEventListener('click', event => {
  const button = event.target.closest('[data-passkey-login], [data-passkey-add]');
  if (!button) return;
  button.disabled = true;
  const run = button.hasAttribute('data-passkey-login') ? passkeyLogin : passkeyAdd;
  // Si la persona cancela o el dispositivo no responde, el botón queda disponible otra vez.
  run().catch(() => {}).finally(() => { button.disabled = false; });
});

document.addEventListener('htmx:afterSwap', showPasskeyButtons);
document.addEventListener('htmx:historyRestore', showPasskeyButtons);
if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', showPasskeyButtons); else showPasskeyButtons();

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

// Al cambiar de pantalla el menú se vuelve a dibujar con los botones ocultos: se restituye
// enseguida el último estado conocido y después se confirma con el navegador.
function restorePwaButtons() {
  showInstall(Boolean(installPrompt));
  if (!pushSupported) return;
  showPushState(pushOn && Notification.permission === 'granted');
  syncPush().catch(() => {});
}
document.addEventListener('htmx:afterSwap', restorePwaButtons);
document.addEventListener('htmx:historyRestore', restorePwaButtons);
window.addEventListener('pageshow', event => { if (event.persisted) restorePwaButtons(); });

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
