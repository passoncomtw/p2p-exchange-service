import axios from 'axios'
import { requestTracker } from 'src/apis/requestTracker'
import { TOKEN_KEY } from 'src/merchant/authSlice'

const REQUEST_TIMEOUT_MS = 30_000

const server = axios.create({
  baseURL: import.meta.env.VITE_API_URL,
  timeout: REQUEST_TIMEOUT_MS,
  headers: { 'Content-Type': 'application/json' },
})

server.interceptors.request.use((config) => {
  config.requestId = crypto.randomUUID()
  requestTracker.start(config.requestId)
  const token = localStorage.getItem(TOKEN_KEY)
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

server.interceptors.response.use(
  (response) => {
    requestTracker.finish(response.config.requestId)
    return response
  },
  (error) => {
    requestTracker.finish(error.config?.requestId)
    return Promise.reject(error)
  },
)

export default server
