import { describe, expect, it, vi } from 'vitest'
import { fetchAll, MAX_ROWS, paginate } from './fetchAll'

const listOf = (count) => vi.fn(async ({ limit, offset }) => ({
  list: Array.from({ length: Math.max(0, Math.min(limit, count - offset)) }, (_, i) => offset + i),
  total: count,
}))

describe('fetchAll', () => {
  it('以每批 100 筆抓到全部為止，並保留篩選參數', async () => {
    const list = listOf(250)

    const result = await fetchAll(list, { status: 'all' })

    expect(result.list).toHaveLength(250)
    expect(result.total).toBe(250)
    expect(list.mock.calls.map(([p]) => p)).toEqual([0, 100, 200].map((offset) => ({ status: 'all', limit: 100, offset })))
  })

  it('超過上限時停止，total 維持後端筆數', async () => {
    const list = listOf(900)

    const result = await fetchAll(list)

    expect(result.list).toHaveLength(MAX_ROWS)
    expect(result.total).toBe(900)
    expect(list).toHaveBeenCalledTimes(5)
  })

  it('paginate 回傳該頁資料與是否有下一頁', () => {
    expect(paginate([1, 2, 3], 1, 2)).toEqual({ rows: [1, 2], hasNext: true })
    expect(paginate([1, 2, 3], 2, 2)).toEqual({ rows: [3], hasNext: false })
  })
})
