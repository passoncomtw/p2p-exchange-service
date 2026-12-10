import { useEffect, useRef } from 'react'
import { merchantWsUrl, wsTicketApi } from 'src/apis/ws'

const ORDER_EVENT = 'order.status.changed'
const BASE_DELAY_MS = 1_000
const MAX_DELAY_MS = 30_000
const NORMAL_CLOSURE = 1000
const HTTP_UNAUTHORIZED = 401
const HTTP_FORBIDDEN = 403

// 第 attempt 次（從 0 起算）重連前的等待時間：1、2、4、8、16 秒，之後固定 30 秒
export const reconnectDelay = (attempt) => Math.min(BASE_DELAY_MS * 2 ** attempt, MAX_DELAY_MS)

// 以 WebSocket 接收本商家的訂單狀態事件；連線成功、收到訂單事件、分頁回到可見時呼叫 onChange 重讀訂單。
// 斷線以指數退避不限次數重連；token 更換時重新連線；沒有 token 或卸載時關閉
export function useOrderPush(token, onChange) {
  const onChangeRef = useRef(onChange)

  useEffect(() => {
    onChangeRef.current = onChange
  }, [onChange])

  useEffect(() => {
    if (!token) return undefined
    let disposed = false
    let socket = null
    let timer = null
    let attempt = 0

    const notifyChange = () => onChangeRef.current?.()

    const scheduleReconnect = () => {
      if (disposed || timer) return
      const delay = reconnectDelay(attempt)
      attempt += 1
      timer = setTimeout(() => {
        timer = null
        connect()
      }, delay)
    }

    const connect = async () => {
      let ticket
      try {
        ticket = (await wsTicketApi.issue()).ticket
      } catch (error) {
        const status = error?.response?.status
        // 401 由 API 攔截器登出、403 導向首次設定；token 改變時本 effect 會重新連線
        if (status !== HTTP_UNAUTHORIZED && status !== HTTP_FORBIDDEN) scheduleReconnect()
        return
      }
      if (disposed) return
      const ws = new WebSocket(merchantWsUrl(ticket))
      socket = ws
      ws.onopen = () => {
        attempt = 0
        // 斷線期間的事件不會補送，連上後重讀一次
        notifyChange()
      }
      ws.onmessage = (event) => {
        let message
        try {
          message = JSON.parse(event.data)
        } catch {
          return
        }
        if (message?.type === ORDER_EVENT) notifyChange()
      }
      ws.onclose = () => {
        if (socket === ws) socket = null
        scheduleReconnect()
      }
    }

    const onVisibilityChange = () => {
      if (document.visibilityState !== 'visible') return
      notifyChange()
      // 背景分頁的計時器可能被瀏覽器延後；回到前景且正在等待重連時立即重連
      if (!socket && timer) {
        clearTimeout(timer)
        timer = null
        connect()
      }
    }

    connect()
    document.addEventListener('visibilitychange', onVisibilityChange)
    return () => {
      disposed = true
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisibilityChange)
      if (socket) {
        socket.onclose = null
        socket.close(NORMAL_CLOSURE)
      }
    }
  }, [token])
}
