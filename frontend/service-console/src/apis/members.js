import server from './index'

export const membersApi = {
  list: (params) => server.get('/backend/members', { params }).then((r) => r.data.data),
  // reason 會顯示給該使用者；操作人由後端取自登入 token
  suspendOrdering: (id, reason) => server.post(`/backend/members/${id}/suspend`, { reason }),
  resumeOrdering: (id) => server.post(`/backend/members/${id}/resume`),
  // 僅超級管理員（後端獨立權限 manual_deposit）；回 { currency, available_balance, frozen_balance }
  deposit: (id, { currency, amount }) => server.post(`/backend/members/${id}/deposit`, { currency, amount }).then((r) => r.data.data),
}
