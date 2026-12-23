// サーバが版と資産の一覧を差し込んで配信する。資産が変わると版が変わり、古い保存内容は消える。
'use strict';
const VERSION = '__VERSION__';
const STATIC = `static-${VERSION}`;
const DATA = 'data-v1';
const SHELL = '/';
const ASSETS = "__ASSETS__";

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(STATIC).then((cache) => cache.addAll([SHELL, ...ASSETS])).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(caches.keys()
    .then((keys) => Promise.all(keys.filter((key) => key !== STATIC && key !== DATA).map((key) => caches.delete(key))))
    .then(() => self.clients.claim()));
});

async function cacheFirst(request, name) {
  const cache = await caches.open(name);
  const hit = await cache.match(request);
  if (hit) return hit;
  const response = await fetch(request);
  if (response.ok) await cache.put(request, response.clone());
  return response;
}

// 保存してある内容をすぐ返し、裏で確かめる。変わっていれば画面に知らせる。
async function staleWhileRevalidate(event, name, key, notify) {
  const cache = await caches.open(name);
  const hit = await cache.match(key);
  const update = fetch(key, { cache: 'no-cache' }).then(async (response) => {
    if (!response.ok) return response;
    const changed = hit && hit.headers.get('etag') !== response.headers.get('etag');
    await cache.put(key, response.clone());
    if (notify && changed) {
      for (const client of await self.clients.matchAll()) client.postMessage({ type: 'updated', url: event.request.url });
    }
    if (name === DATA) await trim(cache);
    return response;
  });
  if (!hit) return update;
  event.waitUntil(update.catch(() => {}));
  return hit;
}

async function trim(cache) {
  const keys = await cache.keys();
  await Promise.all(keys.slice(0, Math.max(0, keys.length - 300)).map((key) => cache.delete(key)));
}

self.addEventListener('fetch', (event) => {
  const { request } = event;
  const url = new URL(request.url);
  if (request.method !== 'GET' || url.origin !== self.location.origin) return;
  if (url.pathname.startsWith('/assets/') || url.pathname.startsWith('/logos/')) {
    event.respondWith(cacheFirst(request, STATIC));
  } else if ((url.pathname.startsWith('/api/v1/') || url.pathname.startsWith('/ui/')) && !url.search) {
    event.respondWith(staleWhileRevalidate(event, DATA, request, true));
  } else if (request.mode === 'navigate') {
    // 画面の描画はどの URL でも同じ殻でできるので、"/" の HTML を使い回す。
    event.respondWith(staleWhileRevalidate(event, STATIC, SHELL, false));
  }
});
