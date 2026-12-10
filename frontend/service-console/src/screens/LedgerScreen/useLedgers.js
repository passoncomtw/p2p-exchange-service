import { useCallback } from 'react'
import { ledgersApi } from 'src/apis/ledgers'
import { useRequest } from 'console-web/hooks/useRequest'
import { fetchAll, paginate } from 'src/utils/fetchAll'
import { categoryCount, REF_PREFIXES } from './categories'

const newestFirst = (a, b) => new Date(b.createdAt) - new Date(a.createdAt) || b.id - a.id

// 單一來源由後端分頁；多個來源需全部抓回合併後在前端分頁
const fetchPage = async ({ sources }, page, pageSize) => {
  if (sources.length === 1) {
    const { list, total } = await ledgersApi.list({ ...sources[0], limit: pageSize, offset: (page - 1) * pageSize })
    return { rows: list, total }
  }
  const results = await Promise.all(sources.map((source) => fetchAll(ledgersApi.list, source)))
  const merged = results.flatMap((result) => result.list).sort(newestFirst)
  return { rows: paginate(merged, page, pageSize).rows, total: merged.length }
}

// 後端的 counts 只受單號前綴影響，各前綴取一次即可算出所有分類筆數
const fetchCounts = async () => Object.fromEntries(await Promise.all(
  REF_PREFIXES.map(async (ref) => [ref, (await ledgersApi.list({ type: '', ref, limit: 1, offset: 0 })).counts ?? {}]),
))

export const useLedgers = (category, page, pageSize) => {
  const fetchRows = useCallback(() => fetchPage(category, page, pageSize), [category, page, pageSize])
  const ledgers = useRequest(fetchRows)
  const counts = useRequest(fetchCounts)

  return {
    rows: ledgers.data?.rows,
    total: ledgers.data?.total ?? 0,
    loading: ledgers.loading,
    error: ledgers.error,
    countOf: (item) => categoryCount(item, counts.data ?? {}),
  }
}
