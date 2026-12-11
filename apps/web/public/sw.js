// PROViO service worker. Its one job: show offline.html when a page cannot be
// reached. Pages and API answers are never stored, because they hold a seller's
// figures, differ per login and would be out of date; scripts and images already
// live in the browser's own cache.
// Raise VERSION whenever offline.html or its icon changes.
const VERSION = "v1";
const CACHE = `provio-offline-${VERSION}`;
const OFFLINE = "/offline.html";

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(CACHE)
      .then((cache) => cache.addAll([OFFLINE, "/pwa/icon-192.png"].map((url) => new Request(url, { cache: "reload" }))))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    (async () => {
      for (const key of await caches.keys()) {
        if (key.startsWith("provio-") && key !== CACHE) await caches.delete(key);
      }
      // Lets the page request start while this worker wakes up.
      if (self.registration.navigationPreload) await self.registration.navigationPreload.enable();
      await self.clients.claim();
    })(),
  );
});

self.addEventListener("fetch", (event) => {
  const { request } = event;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  if (url.pathname === "/pwa/icon-192.png") {
    event.respondWith(fetch(request).catch(async () => (await caches.match(url.pathname)) ?? Response.error()));
    return;
  }
  if (request.mode !== "navigate" || url.pathname.startsWith("/api/")) return;
  event.respondWith(
    (async () => {
      try {
        return (await event.preloadResponse) || (await fetch(request));
      } catch {
        return (await caches.match(OFFLINE)) ?? Response.error();
      }
    })(),
  );
});
