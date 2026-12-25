import PocketBase, { ClientResponseError, type SendOptions } from 'pocketbase'

// In dev (Vite on :5173), the /api and /_ paths are proxied to PocketBase on
// :8090 by vite.config.ts, so a same-origin client works in both dev and prod
// — the bundle never bakes in a hard-coded backend host.
//
// VITE_PB_URL is an escape hatch for environments where the SPA is hosted
// separately from the API (we don't ship that way, but the override is cheap).
const url = import.meta.env.VITE_PB_URL ?? window.location.origin

export const pb = new PocketBase(url)

// The server answers 401 to every request that carries a token it no longer
// accepts (expired, password changed, user deleted), public pages included.
// So when that happens, drop the session and read the page again as a guest.
// A write is not repeated: a guest may not write, and the 401 says why it
// failed better than the 404 that a guest would get.
//
// The SDK can also do the dropping, but it drops whatever session is current,
// even one from a sign-in that finished while the rejected request was under
// way. So that is off.
pb.autoClearAuthStore(false)
const send = pb.send.bind(pb)
pb.send = async <T>(path: string, options: SendOptions): Promise<T> => {
  const token = pb.authStore.token
  try {
    return await send<T>(path, options)
  } catch (err) {
    if (!token || !(err instanceof ClientResponseError) || err.status !== 401) throw err
    // A sign-in may have finished meanwhile; keep the new session.
    if (pb.authStore.token === token) pb.authStore.clear()
    if ((options.method ?? 'GET').toUpperCase() !== 'GET') throw err
    // Without a request key: clearing the session can start the same request
    // elsewhere (the docs store does), and the two must not cancel each other.
    return send<T>(path, { ...options, requestKey: null })
  }
}

// <img> requests cannot send the Authorization header, so the auth token is
// mirrored into a cookie that only /api/files/ receives. The assets download
// hook (internal/hooks/assets.go) reads it to decide whether an image on a
// private page may be served. SameSite=Strict keeps other sites from using it.
pb.authStore.onChange(() => {
  const secure = window.location.protocol === 'https:' ? '; Secure' : ''
  document.cookie = pb.authStore.isValid
    ? `pbwiki_auth=${pb.authStore.token}; Path=/api/files/; SameSite=Strict${secure}`
    : 'pbwiki_auth=; Path=/api/files/; Max-Age=0'
}, true)
