const STALE_REQUEST_MS = 60_000

const pendingRequests = new Map()
const listeners = new Set()

const notify = () => listeners.forEach((listener) => listener())

export const requestTracker = {
  start(requestId) {
    if (pendingRequests.has(requestId)) return
    const staleTimer = setTimeout(() => requestTracker.finish(requestId), STALE_REQUEST_MS)
    pendingRequests.set(requestId, staleTimer)
    notify()
  },
  finish(requestId) {
    const staleTimer = pendingRequests.get(requestId)
    if (staleTimer === undefined) return
    clearTimeout(staleTimer)
    pendingRequests.delete(requestId)
    notify()
  },
  subscribe(listener) {
    listeners.add(listener)
    return () => listeners.delete(listener)
  },
  hasPending: () => pendingRequests.size > 0,
}
