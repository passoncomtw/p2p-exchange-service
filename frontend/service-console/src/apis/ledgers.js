import server from './index'

// 營運帳務流水（唯讀，超級管理員與財務）
export const ledgersApi = {
  // params: { type, limit, offset }；空的 type 不送出；回 { list, total, counts }
  list: ({ type, limit, offset }) =>
    server.get('/backend/ledgers', { params: { type: type || undefined, limit, offset } }).then((r) => r.data.data),
}
