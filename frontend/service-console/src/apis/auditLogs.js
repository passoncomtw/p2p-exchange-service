import server from './index'

// 稽核紀錄（唯讀，只給超級管理員）
export const auditLogsApi = {
  // source 為七種來源之一；limit 1 至 100、offset 0 至 10000；回 { source, list, total }
  list: ({ source, limit, offset }) =>
    server.get('/backend/audit-logs', { params: { source, limit, offset } }).then((r) => r.data.data),
}
