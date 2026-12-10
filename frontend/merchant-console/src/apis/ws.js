import server from './index'
import { unwrap } from './response'

const WS_PATH = '/ws/merchant'

// 一次性連線票券：30 秒內有效、只能使用一次。背景請求，不顯示全畫面 loading；401 仍由攔截器登出
export const wsTicketApi = {
  issue: () => server.post('/merchant/ws-ticket', undefined, { silent: true }).then(unwrap),
}

// 由 API 基底網址推導 WebSocket 網址（http → ws、https → wss，保留基底路徑）；未設定時使用目前頁面的來源
export const merchantWsUrl = (ticket, apiUrl = import.meta.env.VITE_API_URL, location = window.location) => {
  const url = new URL(apiUrl || location.origin, location.href)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  url.pathname = `${url.pathname.replace(/\/+$/, '')}${WS_PATH}`
  url.search = new URLSearchParams({ ticket }).toString()
  url.hash = ''
  return url.toString()
}
