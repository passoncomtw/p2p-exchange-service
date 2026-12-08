import server from './index'

// 系統設定僅超級管理員可查詢與修改；修改為整份取代，操作人由後端取自登入 token
export const settingsApi = {
  get: () => server.get('/backend/settings').then((r) => r.data.data),
  save: (values) => server.put('/backend/settings', values).then((r) => r.data.data),
}
