import { act, renderHook, waitFor } from '@testing-library/react'
import { useRequest } from 'console-web/hooks/useRequest'
import { requestTracker } from 'console-web/apis/requestTracker'
import server from 'src/apis'

describe('useRequest refresh', () => {
  const renderRequest = async (fetcher) => {
    const hook = renderHook(() => useRequest(fetcher))
    await waitFor(() => expect(hook.result.current.loading).toBe(false))
    return hook
  }

  it('不進入 loading，並以 silent 呼叫 fetcher', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce('舊').mockResolvedValueOnce('新')
    const { result } = await renderRequest(fetcher)

    await act(() => result.current.refresh())

    expect(fetcher).toHaveBeenLastCalledWith({ silent: true })
    expect(result.current).toMatchObject({ data: '新', loading: false, error: false })
  })

  it('失敗時保留現有資料', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce('舊').mockRejectedValueOnce(new Error('離線'))
    const { result } = await renderRequest(fetcher)

    await act(() => result.current.refresh())

    expect(result.current).toMatchObject({ data: '舊', error: false })
  })

  it('前景查詢進行中不另外發出背景更新', async () => {
    const fetcher = vi.fn(() => new Promise(() => {}))
    const { result } = renderHook(() => useRequest(fetcher))

    await act(async () => { result.current.refresh() })

    expect(fetcher).toHaveBeenCalledTimes(1)
  })
})

describe('silent 請求', () => {
  const adapter = async (config) => ({ data: {}, status: 200, statusText: 'OK', headers: {}, config })

  it.each([[true, false], [false, true]])('silent=%s 時是否顯示全畫面 loading 為 %s', async (silent, tracked) => {
    const listener = vi.fn()
    const unsubscribe = requestTracker.subscribe(listener)

    await server.get('/merchant/orders', { silent, adapter })

    unsubscribe()
    expect(listener.mock.calls.length > 0).toBe(tracked)
  })
})
