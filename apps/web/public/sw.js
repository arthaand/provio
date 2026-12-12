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
      // Never enable navigation preload: for the /api/ pages this worker leaves to the
      // browser it sends every request twice, and the second Google or Shopee callback
      // is refused because its code is used. Earlier versions enabled it, and the browser
      // remembers that until it is switched off.
      if (self.registration.navigationPreload) await self.registration.navigationPreload.disable();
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
        return await fetch(request);
      } catch {
        return (await caches.match(OFFLINE)) ?? Response.error();
      }
    })(),
  );
});

// Push notifications (Settings › Suara Profit): the server sends {title, body, url, tag}.
self.addEventListener("push", (event) => {
  let data = {};
  try {
    data = event.data ? event.data.json() : {};
  } catch {
    data = { body: event.data ? event.data.text() : "" };
  }
  const title = data.title || "PROViO";
  event.waitUntil(
    self.registration.showNotification(title, {
      body: data.body || "",
      icon: "/pwa/icon-192.png",
      badge: "/pwa/icon-192.png",
      tag: data.tag || "provio",
      renotify: true,
      data: { url: data.url || "/" },
    }),
  );
});

// A click opens the page of the notification, in a PROViO tab when one is open.
self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const target = new URL((event.notification.data && event.notification.data.url) || "/", self.location.origin).href;
  event.waitUntil(
    (async () => {
      const tabs = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
      for (const tab of tabs) {
        if (new URL(tab.url).origin === self.location.origin && "focus" in tab) {
          await tab.focus();
          if ("navigate" in tab) await tab.navigate(target);
          return;
        }
      }
      await self.clients.openWindow(target);
    })(),
  );
});
