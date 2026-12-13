import server from './index'

// 稽核紀錄（唯讀，只給超級管理員）；list 項目欄位依 source 而定
export const auditLogsApi = {
  // params: { source, limit, offset }；回 { source, list, total }
  list: (params) => server.get('/backend/audit-logs', { params }).then((r) => r.data.data),
}
