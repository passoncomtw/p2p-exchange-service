import { env } from '../config/env.js'

const unwrap = async (res) => {
  const body = await res.json()
  if (!res.ok || body.code !== 0) {
    throw Object.assign(new Error(body.message ?? res.statusText), { status: res.status, body })
  }
  return body.data
}

const request = (method, path, payload, token) =>
  fetch(`${env.apiUrl}${path}`, {
    method,
    headers: {
      'Content-Type': 'application/json',
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    ...(payload !== undefined ? { body: JSON.stringify(payload) } : {}),
  }).then(unwrap)

export const apiClient = {
  get: (path, token) => request('GET', path, undefined, token),
  post: (path, payload, token) => request('POST', path, payload, token),
  put: (path, payload, token) => request('PUT', path, payload, token),
}
