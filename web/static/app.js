// Comportamiento mínimo del cliente. Todo funciona también sin JavaScript;
// htmx (hx-boost) hace las navegaciones parciales.
'use strict';

let unsavedOrder = false;

function updateTotal(root = document) {
  const output = root.querySelector('#order-total') || document.getElementById('order-total');
  if (!output) return;
  const base = Number(document.querySelector('[data-order-base-total]')?.dataset.orderBaseTotal || 0);
  const total = Array.from(document.querySelectorAll('[data-price]'))
    .reduce((sum, input) => sum + Number(input.dataset.price) * (Number(input.value || 0) - Number(input.dataset.originalQuantity || 0)), base);
  const text = 'G. ' + total.toLocaleString('es-PY');
  if (output.textContent !== text) {
    output.textContent = text;
    output.classList.remove('tick');
    void output.offsetWidth; // reinicia la animación
    output.classList.add('tick');
  }
  document.querySelectorAll('[data-product-id]').forEach(row => {
    const input = row.querySelector('[data-price]');
    row.classList.toggle('has-qty', Boolean(input && Number(input.value) > 0));
  });
}

const money = n => 'G. ' + Math.abs(n).toLocaleString('es-PY');

// Formulario de pago: muestra solo el importe del modo elegido y el saldo que queda.
function syncPaymentFields(root = document) {
  const forms = root.matches?.('form.payment-form') ? [root] : root.querySelectorAll('form.payment-form');
  forms.forEach(form => {
    const mode = form.elements.payment_mode.value;
    form.querySelectorAll('[data-mode]').forEach(label => {
      const on = label.dataset.mode === mode;
      label.hidden = !on;
      const input = label.querySelector('input');
      input.disabled = !on;
      input.required = on;
    });
    const total = Number(form.dataset.total), paid = Number(form.dataset.paid);
    const after = {
      add: paid + Number(form.elements.received.value || 0),
      paid: total,
      amount: Number(form.elements.paid_amount.value || 0),
      pending: 0,
    }[mode];
    const balance = total - after;
    form.querySelector('.payment-after').textContent =
      balance > 0 ? 'Queda ' + money(balance) + ' a cobrar' : balance < 0 ? 'Quedan ' + money(balance) + ' a devolver' : 'Queda saldado';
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

function init(root) {
  measureRail();
  // La pestaña actual siempre a la vista cuando la fila se desplaza (celular).
  document.querySelector('.section-nav a[aria-current="page"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  updateTotal(root);
  syncPaymentFields(root);
  settleHash();
}
addEventListener('resize', measureRail);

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

// Confirmación de acciones.
document.addEventListener('click', event => {
  const button = event.target.closest('button[data-confirm]');
  if (button && !window.confirm(button.dataset.confirm)) {
    event.preventDefault();
    event.stopImmediatePropagation();
  }
}, true);

document.addEventListener('change', event => {
  if (event.target.matches('select[name="payment_mode"]')) syncPaymentFields(event.target.form);
  if (event.target.closest('form.order-form')) unsavedOrder = true;
});
document.addEventListener('input', event => {
  if (event.target.matches('[data-price]')) updateTotal();
  if (event.target.closest('form.payment-form')) syncPaymentFields(event.target.form);
  if (event.target.closest('form.order-form')) unsavedOrder = true;
});
document.addEventListener('submit', event => {
  if (event.target.matches('form.order-form')) unsavedOrder = false;
});
window.addEventListener('beforeunload', event => {
  if (unsavedOrder) { event.preventDefault(); event.returnValue = ''; }
});

// Buscar con cambios sin guardar reemplazaría la lista: se pide guardar primero.
document.addEventListener('htmx:beforeRequest', event => {
  const form = event.detail.elt.closest?.('form[data-search]');
  if (!form) {
    // Con cambios sin guardar, navegar sin htmx para que el navegador pida confirmación.
    const config = event.detail.requestConfig;
    if (unsavedOrder && config?.boosted && config.verb === 'get') {
      event.preventDefault();
      window.location.assign(config.path);
    }
    return;
  }
  let status = form.querySelector('.search-status');
  if (!status) {
    status = document.createElement('small');
    status.className = 'search-status muted';
    status.setAttribute('role', 'status');
    status.setAttribute('aria-live', 'polite');
    form.append(status);
  }
  if (unsavedOrder) {
    event.preventDefault();
    status.textContent = 'Guardá los cambios pendientes antes de buscar.';
    status.hidden = false;
  } else {
    status.hidden = true;
  }
});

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

  const target = visibleTarget(step.dataset.target);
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
