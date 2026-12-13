import { act, renderHook, waitFor } from '@testing-library/react'
import { useRequest } from 'console-web/hooks/useRequest'
import { merchantWsUrl, wsTicketApi } from 'src/apis/ws'
import { reconnectDelay, useOrderPush } from 'src/hooks/useOrderPush'

vi.mock('src/apis/ws', async (importOriginal) => ({
  ...(await importOriginal()),
  wsTicketApi: { issue: vi.fn() },
}))

class FakeWebSocket {
  static instances = []

  constructor(url) {
    this.url = url
    this.closeCode = null
    FakeWebSocket.instances.push(this)
  }

  close(code) {
    this.closeCode = code
  }

  serverOpen() {
    this.onopen?.()
  }

  serverSend(data) {
    this.onmessage?.({ data: typeof data === 'string' ? data : JSON.stringify(data) })
  }

  serverDrop() {
    this.onclose?.({ code: 1006 })
  }
}

const sockets = () => FakeWebSocket.instances
const lastSocket = () => FakeWebSocket.instances.at(-1)
const flush = () => act(() => vi.advanceTimersByTimeAsync(0))
const advance = (ms) => act(() => vi.advanceTimersByTimeAsync(ms))

const orderEvent = { type: 'order.status.changed', data: { order_id: 1, status: 'paid' } }

describe('useOrderPush', () => {
  let setIntervalSpy

  beforeEach(() => {
    vi.useFakeTimers()
    FakeWebSocket.instances = []
    vi.stubGlobal('WebSocket', FakeWebSocket)
    setIntervalSpy = vi.spyOn(globalThis, 'setInterval')
    wsTicketApi.issue.mockReset()
    wsTicketApi.issue.mockResolvedValue({ ticket: 'ticket-1', expiresIn: 30 })
  })

  afterEach(() => {
    // 任何情境都不得以 setInterval 定時輪詢
    expect(setIntervalSpy).not.toHaveBeenCalled()
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  const renderPush = async (token = 'token-a', onChange = vi.fn()) => {
    const hook = renderHook(({ t }) => useOrderPush(t, onChange), { initialProps: { t: token } })
    await flush()
    return { ...hook, onChange }
  }

  it('沒有 token 時不取票券也不連線', async () => {
    await renderPush(null)
    expect(wsTicketApi.issue).not.toHaveBeenCalled()
    expect(sockets()).toHaveLength(0)
  })

  it('以取得的票券連線，網址由 API 基底推導', async () => {
    await renderPush()
    expect(wsTicketApi.issue).toHaveBeenCalledTimes(1)
    expect(sockets()).toHaveLength(1)
    expect(lastSocket().url).toBe(merchantWsUrl('ticket-1'))
    expect(lastSocket().url).toMatch(/^wss?:\/\/.+\/ws\/merchant\?ticket=ticket-1$/)
  })

  it('斷線超過 5 次仍持續重連，延遲以指數退避且上限 30 秒，每次重連都重新取票券', async () => {
    await renderPush()
    const expected = [1_000, 2_000, 4_000, 8_000, 16_000, 30_000, 30_000, 30_000]
    expected.forEach((delay, attempt) => expect(reconnectDelay(attempt)).toBe(delay))

    for (const [attempt, delay] of expected.entries()) {
      lastSocket().serverDrop()
      await advance(delay - 1)
      expect(sockets()).toHaveLength(attempt + 1)
      await advance(1)
      expect(sockets()).toHaveLength(attempt + 2)
    }
    expect(wsTicketApi.issue).toHaveBeenCalledTimes(expected.length + 1)
  })

  it('連線成功後退避歸零', async () => {
    await renderPush()
    lastSocket().serverDrop()
    await advance(1_000)
    lastSocket().serverDrop()
    await advance(2_000)
    expect(sockets()).toHaveLength(3)

    lastSocket().serverOpen()
    lastSocket().serverDrop()
    await advance(1_000)
    expect(sockets()).toHaveLength(4)
  })

  it('每次 onopen 與收到訂單事件時補讀，其他訊息不觸發', async () => {
    const { onChange } = await renderPush()
    lastSocket().serverOpen()
    expect(onChange).toHaveBeenCalledTimes(1)

    lastSocket().serverSend(orderEvent)
    expect(onChange).toHaveBeenCalledTimes(2)

    lastSocket().serverSend({ type: 'wallet.balance.changed', data: {} })
    lastSocket().serverSend('not json')
    expect(onChange).toHaveBeenCalledTimes(2)

    // 重連成功後再補讀一次（斷線期間的事件不會補送）
    lastSocket().serverDrop()
    await advance(1_000)
    lastSocket().serverOpen()
    expect(onChange).toHaveBeenCalledTimes(3)
  })

  it('分頁回到可見時補讀，正在等待重連時立即重連', async () => {
    const { onChange } = await renderPush()
    lastSocket().serverDrop()
    expect(sockets()).toHaveLength(1)

    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    document.dispatchEvent(new Event('visibilitychange'))
    await flush()
    visibility.mockRestore()

    expect(onChange).toHaveBeenCalledTimes(1)
    expect(sockets()).toHaveLength(2)
  })

  it('分頁隱藏時不補讀', async () => {
    const { onChange } = await renderPush()
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    document.dispatchEvent(new Event('visibilitychange'))
    visibility.mockRestore()
    expect(onChange).not.toHaveBeenCalled()
  })

  it('卸載時關閉連線，之後不再重連', async () => {
    const { unmount } = await renderPush()
    const socket = lastSocket()
    unmount()
    expect(socket.closeCode).toBe(1000)

    socket.serverDrop()
    await advance(60_000)
    expect(sockets()).toHaveLength(1)
    expect(wsTicketApi.issue).toHaveBeenCalledTimes(1)
  })

  it('等待重連時卸載不再連線', async () => {
    const { unmount } = await renderPush()
    lastSocket().serverDrop()
    unmount()
    await advance(60_000)
    expect(sockets()).toHaveLength(1)
  })

  it('取票券尚未完成就卸載時不建立連線', async () => {
    let resolveTicket
    wsTicketApi.issue.mockReturnValueOnce(new Promise((resolve) => { resolveTicket = resolve }))
    const { unmount } = await renderPush()
    unmount()
    resolveTicket({ ticket: 'late' })
    await flush()
    expect(sockets()).toHaveLength(0)
  })

  it('token 更換時關閉舊連線並以新 token 重新連線', async () => {
    const { rerender } = await renderPush('token-a')
    const first = lastSocket()
    wsTicketApi.issue.mockResolvedValueOnce({ ticket: 'ticket-2', expiresIn: 30 })

    rerender({ t: 'token-b' })
    await flush()

    expect(first.closeCode).toBe(1000)
    expect(sockets()).toHaveLength(2)
    expect(lastSocket().url).toContain('ticket=ticket-2')
  })

  it.each([401, 403])('取票券回 %s 時不重試（由既有流程登出或導向首次設定）', async (status) => {
    wsTicketApi.issue.mockRejectedValueOnce({ response: { status } })
    await renderPush()
    await advance(60_000)
    expect(wsTicketApi.issue).toHaveBeenCalledTimes(1)
    expect(sockets()).toHaveLength(0)
  })

  it('取票券暫時失敗（503、網路錯誤）時以退避重試', async () => {
    wsTicketApi.issue
      .mockRejectedValueOnce({ response: { status: 503 } })
      .mockRejectedValueOnce(new Error('Network Error'))
    await renderPush()
    await advance(1_000)
    expect(wsTicketApi.issue).toHaveBeenCalledTimes(2)
    await advance(2_000)
    expect(wsTicketApi.issue).toHaveBeenCalledTimes(3)
    expect(sockets()).toHaveLength(1)
  })
})

describe('merchantWsUrl', () => {
  const location = { origin: 'http://localhost:3001', href: 'http://localhost:3001/orders' }

  it.each([
    ['http://api.example.com', 'ws://api.example.com/ws/merchant?ticket=abc'],
    ['https://api.example.com/', 'wss://api.example.com/ws/merchant?ticket=abc'],
    ['https://example.com/api', 'wss://example.com/api/ws/merchant?ticket=abc'],
    [undefined, 'ws://localhost:3001/ws/merchant?ticket=abc'],
    ['', 'ws://localhost:3001/ws/merchant?ticket=abc'],
  ])('VITE_API_URL=%s → %s', (apiUrl, expected) => {
    expect(merchantWsUrl('abc', apiUrl, location)).toBe(expected)
  })

  it('票券經過網址編碼', () => {
    expect(merchantWsUrl('a+b/c', 'http://h', location)).toBe('ws://h/ws/merchant?ticket=a%2Bb%2Fc')
  })
})

describe('useRequest 背景更新補跑', () => {
  const deferred = () => {
    let resolve
    const promise = new Promise((r) => { resolve = r })
    return { promise, resolve }
  }

  it('背景更新進行中再次要求時，結束後補跑一次（多次要求合併為一次）', async () => {
    const first = deferred()
    const fetcher = vi.fn()
      .mockResolvedValueOnce('初始')
      .mockReturnValueOnce(first.promise)
      .mockResolvedValueOnce('最新')
    const { result } = renderHook(() => useRequest(fetcher))
    await waitFor(() => expect(result.current.data).toBe('初始'))

    act(() => { result.current.refresh() })
    act(() => { result.current.refresh() })
    act(() => { result.current.refresh() })
    expect(fetcher).toHaveBeenCalledTimes(2)

    await act(async () => { first.resolve('過時') })
    await waitFor(() => expect(result.current.data).toBe('最新'))
    expect(fetcher).toHaveBeenCalledTimes(3)
    expect(fetcher).toHaveBeenLastCalledWith({ silent: true })
  })

  it('前景查詢進行中要求背景更新時，前景查詢結束後補跑一次', async () => {
    const initial = deferred()
    const fetcher = vi.fn().mockReturnValueOnce(initial.promise).mockResolvedValueOnce('最新')
    const { result } = renderHook(() => useRequest(fetcher))

    act(() => { result.current.refresh() })
    expect(fetcher).toHaveBeenCalledTimes(1)

    await act(async () => { initial.resolve('初始') })
    await waitFor(() => expect(result.current.data).toBe('最新'))
    expect(fetcher).toHaveBeenCalledTimes(2)
  })

  it('沒有待補跑的要求時不額外查詢', async () => {
    const fetcher = vi.fn().mockResolvedValue('資料')
    const { result } = renderHook(() => useRequest(fetcher))
    await waitFor(() => expect(result.current.loading).toBe(false))
    await act(() => result.current.refresh())
    expect(fetcher).toHaveBeenCalledTimes(2)
  })
})
