// 需在前端計數、篩選或合併的清單逐批抓取；超過上限的舊資料不列入
export const BATCH_SIZE = 100
export const MAX_ROWS = 500

// list(params) 回 { list, total }
export const fetchAll = async (list, params = {}) => {
  const rows = []
  let total = 0
  for (let offset = 0; offset < MAX_ROWS; offset += BATCH_SIZE) {
    const response = await list({ ...params, limit: BATCH_SIZE, offset })
    const batch = response.list ?? []
    rows.push(...batch)
    total = response.total
    if (batch.length === 0 || rows.length >= total) break
  }
  return { list: rows, total }
}

export const paginate = (rows, page, size) => ({
  rows: rows.slice((page - 1) * size, page * size),
  hasNext: page * size < rows.length,
})
