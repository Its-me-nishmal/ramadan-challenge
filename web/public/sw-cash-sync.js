// Imported by the generated Workbox service worker (workbox.importScripts).
// Background Sync cannot reach the auth token, so it only wakes open tabs; the page flushes the IndexedDB queue itself.
self.addEventListener('sync', (event) => {
  if (event.tag !== 'cash-sync') return
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((cs) => cs.forEach((c) => c.postMessage({ type: 'rc-cash-sync' }))),
  )
})
