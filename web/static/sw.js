// Service worker de MeriendaX.
// Las pantallas siempre se piden a la red (pedidos y saldos cambian); sin conexión se muestra /offline.
// Los archivos estáticos versionados se sirven desde caché.
'use strict';

const VERSION = '__ASSETS__';
const STATIC_CACHE = 'meriendax-static-' + VERSION;
const PRECACHE = ['/offline', '/static/app.css?v=' + VERSION, '/static/app.js?v=' + VERSION, '/static/htmx.min.js?v=' + VERSION, '/static/brand.svg', '/static/fonts/archivo-latin.woff2'];

self.addEventListener('install', event => {
  event.waitUntil(caches.open(STATIC_CACHE).then(cache => cache.addAll(PRECACHE)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', event => {
  event.waitUntil(
    caches.keys()
      .then(keys => Promise.all(keys.filter(k => k.startsWith('meriendax-') && k !== STATIC_CACHE).map(k => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', event => {
  const request = event.request;
  if (request.method !== 'GET') return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  if (url.pathname.startsWith('/static/')) {
    event.respondWith(
      caches.match(request).then(hit => hit || fetch(request).then(response => {
        if (response.ok) {
          const copy = response.clone();
          caches.open(STATIC_CACHE).then(cache => cache.put(request, copy));
        }
        return response;
      }))
    );
    return;
  }

  if (request.mode === 'navigate' || request.headers.get('HX-Request')) {
    event.respondWith(fetch(request).catch(() => caches.match('/offline')));
  }
});
