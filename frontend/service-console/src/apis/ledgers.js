import server from './index'

// 營運帳務流水（唯讀，超級管理員與財務）
export const ledgersApi = {
  // params: { type, ref, limit, offset }；ref 為關聯單號前綴；空的 type、ref 不送出；回 { list, total, counts }
  list: ({ type, ref, limit, offset }) =>
    server.get('/backend/ledgers', { params: { type: type || undefined, ref: ref || undefined, limit, offset } }).then((r) => r.data.data),
}
