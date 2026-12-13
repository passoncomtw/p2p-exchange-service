import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'

/** 收到指定類型的後台事件時重新查詢；事件不帶資料，內容一律由 API 依權限取得。 */
export function useReloadOnBackendEvent(eventType, reload) {
  useBackendWebSocket((msg) => {
    if (msg.type === eventType) reload()
  })
}
