const CACHE_NAME = "zonity-shell-v31";
const OFFLINE_URL = "/offline.html";

function offlineResponse() {
  return caches.open(CACHE_NAME).then((cache) => cache.match(OFFLINE_URL)).then((cached) => cached || Response.error());
}

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(CACHE_NAME).then((cache) => cache.addAll([OFFLINE_URL, "/offline.css"])).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((key) => key.startsWith("zonity-shell-") && key !== CACHE_NAME).map((key) => caches.delete(key)))
    )
  );
  self.clients.claim();
});

self.addEventListener("fetch", (event) => {
  const request = event.request;
  const url = new URL(request.url);
  if (request.method !== "GET" || url.origin !== self.location.origin) return;
  if (url.pathname.startsWith("/api/") || url.pathname === "/version" || url.pathname === "/host-metadata.js" || url.pathname.startsWith("/health/") ||
      /^\/(?:app|provider)\/mini-apps(?:\/|$)/.test(url.pathname)) return;

  if (request.mode === "navigate") {
    if (typeof navigator !== "undefined" && navigator.onLine === false) {
      event.respondWith(offlineResponse());
      return;
    }

    event.respondWith(
      fetch(request).catch(offlineResponse)
    );
    return;
  }

  event.respondWith(
    caches.match(request).then((cached) =>
      cached || fetch(request).then((response) => {
        if (response.ok && url.pathname.startsWith("/assets/")) {
          const copy = response.clone();
          void caches.open(CACHE_NAME).then((cache) => cache.put(request, copy));
        }
        return response;
      })
    )
  );
});
