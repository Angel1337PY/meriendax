document.addEventListener('click', event => {
  const button = event.target.closest('[data-auth]');
  if (button) {
    document.querySelectorAll('[data-auth]').forEach(tab => tab.classList.toggle('active', tab === button));
    document.getElementById('login-panel').hidden = button.dataset.auth !== 'login';
    document.getElementById('register-panel').hidden = button.dataset.auth !== 'register';
  }
});
document.addEventListener('click', event => {
  const button = event.target.closest('button[data-confirm]');
  if (button && !window.confirm(button.dataset.confirm)) event.preventDefault();
});
function updateTotal() {
  const quantities = document.querySelectorAll('[data-price]');
  const base = Number(document.querySelector('[data-order-base-total]')?.dataset.orderBaseTotal || 0);
  const total = Array.from(quantities).reduce((sum, input) => sum + Number(input.dataset.price) * (Number(input.value || 0) - Number(input.dataset.originalQuantity || 0)), base);
  const output = document.getElementById('order-total');
  if (output) output.textContent = 'G. ' + total.toLocaleString('es-PY');
}
function syncPaymentFields(root = document) {
  root.querySelectorAll('select[name="payment_mode"]').forEach(mode => {
    const amount = mode.form?.querySelector('input[name="paid_amount"]');
    if (amount) {
      amount.disabled = mode.value !== 'amount';
      amount.required = mode.value === 'amount';
    }
  });
}
updateTotal();
syncPaymentFields();
document.addEventListener('change', event => {
  if (event.target.matches('select[name="payment_mode"]')) syncPaymentFields(event.target.form);
});

let unsavedOrder = false;
window.addEventListener('beforeunload', event => {
  if (unsavedOrder) { event.preventDefault(); event.returnValue = ''; }
});
document.addEventListener('input', event => {
  if (event.target.matches('[data-price]')) updateTotal();
});
document.addEventListener('submit', event => {
  if (event.target.matches('form[method="post"]')) delete event.target.dataset.searchDirty;
  if (event.target.matches('.order-form')) unsavedOrder = false;
});

const photoPreview = document.getElementById('photo-preview');
if (photoPreview) {
  const image = document.getElementById('photo-preview-image');
  document.addEventListener('click', event => {
    const button = event.target.closest('[data-photo-preview]');
    if (button) {
      image.src = button.dataset.photoPreview;
      image.alt = button.dataset.photoTitle;
      document.getElementById('photo-preview-title').textContent = button.dataset.photoTitle;
      photoPreview.showModal();
    }
  });
  document.getElementById('photo-preview-close').addEventListener('click', () => photoPreview.close());
  photoPreview.addEventListener('click', event => {
    const rect = photoPreview.getBoundingClientRect();
    if (event.target === photoPreview && (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom)) photoPreview.close();
  });
  photoPreview.addEventListener('close', () => image.removeAttribute('src'));
}

const searchForms = new WeakSet();
let searchTimer;
let searchRequest;
let searchRevision = 0;

function searchStatus(form, message) {
  let status = form.querySelector('.search-status');
  if (!status) {
    status = document.createElement('small');
    status.className = 'search-status muted';
    status.setAttribute('role', 'status');
    status.setAttribute('aria-live', 'polite');
    form.append(status);
  }
  status.textContent = message;
  status.hidden = !message;
}
function cancelSearch() {
  clearTimeout(searchTimer);
  searchRequest?.abort();
  searchRequest = null;
  searchRevision++;
  document.querySelector('main')?.removeAttribute('aria-busy');
}
function hasUnsavedChanges() {
  return unsavedOrder || Boolean(document.querySelector('form[data-search-dirty]'));
}
function markSearchDirty(event) {
  const form = event.target.closest('form[method="post"]');
  if (!form) return;
  form.dataset.searchDirty = 'true';
  if (form.matches('.order-form')) unsavedOrder = true;
  cancelSearch();
}
document.addEventListener('input', markSearchDirty);
document.addEventListener('change', markSearchDirty);

async function runSearch(form) {
  if (hasUnsavedChanges()) {
    searchStatus(form, 'Guardá los cambios pendientes antes de buscar.');
    return;
  }
  const input = form.querySelector('input[name="q"]');
  const url = new URL(window.location.href);
  for (const [name, value] of new FormData(form)) url.searchParams.set(name, value);
  url.searchParams.delete('p');
  url.searchParams.delete('debts_p');
  if (!input.value.trim()) url.searchParams.delete('q');
  const controller = new AbortController();
  searchRequest = controller;
  const revision = ++searchRevision;
  searchStatus(form, 'Buscando…');
  document.querySelector('main').setAttribute('aria-busy', 'true');
  try {
    const response = await fetch(url, { signal: controller.signal, credentials: 'same-origin', cache: 'no-store' });
    if (!response.ok) throw new Error('No se pudo completar la búsqueda.');
    const page = new DOMParser().parseFromString(await response.text(), 'text/html');
    if (revision !== searchRevision) return;
    if (hasUnsavedChanges()) {
      searchStatus(form, 'Guardá los cambios pendientes antes de buscar.');
      return;
    }
    const nextMain = page.querySelector('main');
    const nextForm = Array.from(nextMain?.querySelectorAll('form[method="get"]') || [])
      .find(candidate => candidate.querySelector('input[name="q"]'));
    if (!nextForm) { window.location.assign(url); return; }
    const focused = document.activeElement === input;
    const selection = [input.selectionStart, input.selectionEnd];
    const oldClear = form.querySelector('[data-clear-search]');
    const nextClear = nextForm.querySelector('[data-clear-search]');
    if (nextClear) {
      if (oldClear) oldClear.setAttribute('href', nextClear.getAttribute('href'));
      else form.append(nextClear);
    } else oldClear?.remove();
    // Reutilizar el buscador conserva el texto y los filtros mientras llegan resultados.
    nextForm.replaceWith(form);
    document.querySelector('main').replaceWith(nextMain);
    document.title = page.title;
    window.history.replaceState(null, '', url);
    if (focused) {
      input.focus({ preventScroll: true });
      if (selection[0] !== null) input.setSelectionRange(...selection);
    }
    updateTotal();
    syncPaymentFields();
    bindSearchForms();
    searchStatus(form, '');
  } catch (error) {
    if (error.name !== 'AbortError' && revision === searchRevision) {
      searchStatus(form, 'No se pudo buscar. Volvé a intentar con el botón Buscar.');
    }
  } finally {
    if (revision === searchRevision) document.querySelector('main')?.removeAttribute('aria-busy');
    if (searchRequest === controller) searchRequest = null;
  }
}

function bindSearchForms() {
  document.querySelectorAll('form[method="get"]').forEach(form => {
    const input = form.querySelector('input[name="q"]');
    if (!input || searchForms.has(form)) return;
    searchForms.add(form);
    const schedule = event => {
      cancelSearch();
      if (event.isComposing) return;
      searchTimer = setTimeout(() => runSearch(form), 400);
    };
    input.addEventListener('input', schedule);
    input.addEventListener('compositionend', schedule);
    form.addEventListener('submit', event => {
      event.preventDefault();
      cancelSearch();
      runSearch(form);
    });
  });
}
bindSearchForms();
