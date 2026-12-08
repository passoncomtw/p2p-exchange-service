import { env } from '../config/env.js'

const unwrap = async (res) => {
  const body = await res.json()
  if (!res.ok) throw Object.assign(new Error(body.message ?? res.statusText), { status: res.status, body })
  return body.data
}

const json = (method, path, payload, token) =>
  fetch(`${env.apiUrl}${path}`, {
    method,
    headers: {
      'Content-Type': 'application/json',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    ...(payload !== undefined ? { body: JSON.stringify(payload) } : {}),
  }).then(unwrap)

export const apiClient = {
  post: (path, payload, token) => json('POST', path, payload, token),
  get: (path, token) => json('GET', path, undefined, token),
  put: (path, payload, token) => json('PUT', path, payload, token),
}
