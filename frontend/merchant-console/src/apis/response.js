import server from './index'

// 後端提領、充值紀錄的單頁上限為 100，超過會退回 20
const PAGE_LIMIT = 100

export const unwrap = (response) => response.data.data

// 後端列表不支援本後台需要的篩選與總數，逐頁取完後在前端處理
export const fetchAll = async (url, params, config) => {
  const rows = []
  for (let offset = 0; ; offset += PAGE_LIMIT) {
    const { list } = unwrap(await server.get(url, { ...config, params: { ...params, limit: PAGE_LIMIT, offset } }))
    rows.push(...(list ?? []))
    if ((list?.length ?? 0) < PAGE_LIMIT) return rows
  }
}
