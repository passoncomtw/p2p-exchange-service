import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter, Route, Routes } from 'react-router'
import { act, render, screen } from '@testing-library/react'
import 'src/i18n'
import authReducer from 'src/slices/authSlice'
import notificationReducer from 'console-web/slices/notificationSlice'
import MainLayout from 'src/layout/MainLayout'
import LoginScreen from 'src/screens/LoginScreen'
import { ordersApi } from 'src/apis/orders'
import { wsTicketApi } from 'src/apis/ws'

vi.mock('src/apis/orders', () => ({
  ordersApi: { summary: vi.fn(async () => ({ statusCounts: { paid: 3 }, listings: [] })) },
}))
vi.mock('src/apis/ws', async (importOriginal) => ({
  ...(await importOriginal()),
  wsTicketApi: { issue: vi.fn(async () => ({ ticket: 'ticket-1', expiresIn: 30 })) },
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
}

beforeEach(() => {
  FakeWebSocket.instances = []
  vi.stubGlobal('WebSocket', FakeWebSocket)
  ordersApi.summary.mockClear()
  wsTicketApi.issue.mockClear()
})

afterEach(() => {
  vi.unstubAllGlobals()
})

const ACTIVE_MERCHANT = { isAuth: true, token: 'x', email: 'a@example.com', name: '範例商行', status: 'active', totpBound: true }

const renderAt = (path, auth) => {
  const store = configureStore({
    reducer: { auth: authReducer, notification: notificationReducer },
    preloadedState: {
      auth: {
        isAuth: false, token: null, email: null, merchantId: null, name: null, status: null,
        mustChangePassword: false, totpBound: false, submitting: false, totpRequired: false, ...auth,
      },
    },
  })
  return render(
    <Provider store={store}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/login" element={<LoginScreen />} />
          <Route path="/" element={<MainLayout />}>
            <Route index element={<div>home</div>} />
          </Route>
        </Routes>
      </MemoryRouter>
    </Provider>,
  )
}

describe('Demo 標示', () => {
  it('登入畫面不顯示 Demo 標籤', () => {
    renderAt('/login', {})
    expect(screen.queryByText('Demo')).not.toBeInTheDocument()
  })

  it('登入後的頁面標題旁顯示 Demo 標籤', () => {
    renderAt('/', ACTIVE_MERCHANT)
    expect(screen.getByText('Demo')).toBeInTheDocument()
  })
})

describe('訂單即時通知', () => {
  // 只以 act 讓 promise 與 effect 跑完；waitFor 本身會用到 setInterval，不能用來檢查「不輪詢」
  const settle = async () => {
    for (let i = 0; i < 5; i += 1) await act(async () => {})
  }

  it('連線成功與收到訂單事件時以背景請求重讀訂單彙總，不輪詢', async () => {
    const setIntervalSpy = vi.spyOn(globalThis, 'setInterval')
    renderAt('/', ACTIVE_MERCHANT)
    await settle()
    expect(wsTicketApi.issue).toHaveBeenCalledTimes(1)
    expect(FakeWebSocket.instances).toHaveLength(1)
    const ws = FakeWebSocket.instances[0]
    const before = ordersApi.summary.mock.calls.length
    expect(before).toBeGreaterThan(0)

    act(() => ws.onopen())
    await settle()
    expect(ordersApi.summary).toHaveBeenCalledTimes(before + 1)
    expect(ordersApi.summary).toHaveBeenLastCalledWith({ silent: true })

    act(() => ws.onmessage({ data: JSON.stringify({ type: 'order.status.changed', data: { order_id: 1, status: 'paid' } }) }))
    await settle()
    expect(ordersApi.summary).toHaveBeenCalledTimes(before + 2)
    expect(ordersApi.summary).toHaveBeenLastCalledWith({ silent: true })

    expect(setIntervalSpy).not.toHaveBeenCalled()
    setIntervalSpy.mockRestore()
  })

  it('離開後台（卸載）時關閉連線', async () => {
    const { unmount } = renderAt('/', ACTIVE_MERCHANT)
    await settle()
    const [ws] = FakeWebSocket.instances
    unmount()
    expect(ws.closeCode).toBe(1000)
  })
})
