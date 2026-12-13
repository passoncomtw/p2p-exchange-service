import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { ordersApi } from 'src/apis/orders'
import notificationReducer from 'console-web/slices/notificationSlice'
import OrderListScreen from '.'

vi.mock('src/apis/orders', () => ({
  ordersApi: { list: vi.fn(), summary: vi.fn(), get: vi.fn(), confirm: vi.fn() },
}))

const RELEASE = '放行'
const CONFIRM = '確認放行'

const ORDER = {
  id: 5,
  orderNo: 'P2P0005',
  listingId: 1,
  listingType: 'sell',
  price: '30',
  buyerId: 2,
  status: 'paid',
  paymentChannel: 'ecpay',
  fiatAmount: '300',
  cryptoAmount: '10',
  paidAmount: '299',
  releasableAmount: '9.966666666666666666',
  releasedAmount: null,
  createdAt: '2026-12-09T02:00:00Z',
}

const NO_ORDERS = { matched: 0, paid: 0, releasing: 0, completed: 0, cancelled: 0, timeout: 0 }

const screenTree = (store, context) => (
  <Provider store={store}>
    <MemoryRouter>
      <Routes>
        <Route element={<Outlet context={context} />}>
          <Route path="/" element={<OrderListScreen />} />
        </Route>
      </Routes>
    </MemoryRouter>
  </Provider>
)

const renderWith = (counts) => {
  const store = configureStore({ reducer: { notification: notificationReducer } })
  const summary = { data: { statusCounts: { ...NO_ORDERS, ...counts }, listings: [] }, reload: vi.fn() }
  const view = render(screenTree(store, { summary, orderVersion: 0 }))
  const push = (nextCounts) => view.rerender(screenTree(store, {
    summary: { ...summary, data: { statusCounts: { ...NO_ORDERS, ...nextCounts }, listings: [] } },
    orderVersion: 1,
  }))
  return { summary, push }
}

const renderScreen = async (order = ORDER, detail = order) => {
  ordersApi.list.mockResolvedValue([order])
  ordersApi.get.mockResolvedValue(detail)
  const view = renderWith({ [order.status]: 1 })
  await screen.findByText(order.orderNo)
  return view
}

const openReleaseDialog = async () => {
  fireEvent.click(screen.getByRole('button', { name: RELEASE }))
  const dialog = await screen.findByRole('dialog')
  await waitFor(() => expect(within(dialog).getByRole('checkbox')).toBeEnabled())
  return within(dialog)
}

describe('商戶訂單放行', () => {
  afterEach(() => vi.clearAllMocks())

  it('未勾選確認不能放行', async () => {
    await renderScreen()
    const dialog = await openReleaseDialog()
    const confirm = dialog.getByRole('button', { name: CONFIRM })

    expect(confirm).toBeDisabled()
    fireEvent.click(confirm)
    expect(ordersApi.confirm).not.toHaveBeenCalled()
    fireEvent.click(dialog.getByRole('checkbox'))
    expect(confirm).toBeEnabled()
  })

  it('請求進行中按鈕停用且只送一次', async () => {
    let finish
    ordersApi.confirm.mockReturnValue(new Promise((resolve) => { finish = resolve }))
    const { summary } = await renderScreen()
    const dialog = await openReleaseDialog()
    fireEvent.click(dialog.getByRole('checkbox'))
    const confirm = dialog.getByRole('button', { name: CONFIRM })

    fireEvent.click(confirm)
    fireEvent.click(confirm)

    expect(confirm).toBeDisabled()
    expect(dialog.getByRole('button', { name: '取消' })).toBeDisabled()
    expect(ordersApi.confirm).toHaveBeenCalledTimes(1)
    expect(ordersApi.confirm).toHaveBeenCalledWith(ORDER.id)
    finish()
    await waitFor(() => expect(summary.reload).toHaveBeenCalled())
  })

  it('確認視窗顯示訂單金額、放行數量與額度流向', async () => {
    await renderScreen()
    const dialog = await openReleaseDialog()

    expect(dialog.getByText('NT$ 300')).toBeInTheDocument()
    expect(dialog.getByText('9.96 USDT')).toBeInTheDocument()
    expect(dialog.getByText('商戶鎖定 → 使用者可用')).toBeInTheDocument()
    expect(dialog.getByText('我確認放行 9.96 USDT 給此訂單使用者')).toBeInTheDocument()
  })

  it('建立即待放行的買幣訂單（matched）可放行，放行數量取自後端', async () => {
    const order = { ...ORDER, listingType: 'buy', status: 'matched', paidAmount: null, releasableAmount: '10', releaseDeadline: '2026-12-09T02:15:00Z' }
    await renderScreen(order)
    expect(within(screen.getByRole('table')).getByText('待放行')).toBeInTheDocument()
    const dialog = await openReleaseDialog()

    expect(dialog.getByText('10.00 USDT')).toBeInTheDocument()
    expect(dialog.getByText('使用者鎖定 → 商戶可用')).toBeInTheDocument()
    expect(dialog.getByText('我確認放行此訂單，收下使用者的 10.00 USDT')).toBeInTheDocument()
  })

  it('後端未提供放行數量的訂單（部署前遺留的 matched）不顯示放行按鈕', async () => {
    await renderScreen({ ...ORDER, status: 'matched', paidAmount: null, releasableAmount: null })
    expect(screen.getByText('待買家付款')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: RELEASE })).not.toBeInTheDocument()
  })

  it('後端標記逾時者顯示「待放行・已逾時」', async () => {
    await renderScreen({ ...ORDER, releaseOverdue: true })
    expect(screen.getByText('待放行・已逾時')).toBeInTheDocument()
  })

  it('已取消訂單的詳情顯示退回流向與處理紀錄，沒有放行按鈕', async () => {
    await renderScreen({ ...ORDER, status: 'cancelled', releasableAmount: null })
    fireEvent.click(screen.getByRole('tab', { name: /已取消/ }))
    fireEvent.click(await screen.findByRole('button', { name: '詳情' }))
    const drawer = within(await screen.findByRole('dialog', { name: ORDER.orderNo }))

    expect(drawer.getByText('數量退回掛單')).toBeInTheDocument()
    expect(drawer.getByText(/使用者取消訂單，數量退回掛單/)).toBeInTheDocument()
    expect(drawer.queryByRole('button', { name: RELEASE })).not.toBeInTheDocument()
  })
})

describe('商戶訂單分頁', () => {
  beforeEach(() => ordersApi.list.mockResolvedValue([ORDER]))
  afterEach(() => vi.clearAllMocks())

  const lastQuery = () => ordersApi.list.mock.lastCall[0]

  it('分頁數量取自彙總，列表只查目前分頁的狀態', async () => {
    renderWith({ matched: 3, paid: 45, completed: 7, cancelled: 2 })
    await screen.findByText(ORDER.orderNo)

    expect(screen.getByRole('tab', { name: /待放行\s*48/ })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: /已取消\s*2/ })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: /全部\s*57/ })).toBeInTheDocument()
    expect(lastQuery()).toEqual({ status: 'matched,paid', limit: 20, offset: 0 })

    fireEvent.click(screen.getByRole('tab', { name: /全部/ }))
    await waitFor(() => expect(lastQuery()).toEqual({ status: undefined, limit: 20, offset: 0 }))
  })

  it('換頁查詢下一段，切換分頁回到第一頁', async () => {
    renderWith({ matched: 40, paid: 5 })
    await screen.findByText(ORDER.orderNo)
    expect(screen.getByRole('navigation', { name: '訂單分頁' })).toHaveTextContent('第 1–20 筆，共 45 筆')

    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(lastQuery()).toEqual({ status: 'matched,paid', limit: 20, offset: 20 }))
    fireEvent.click(screen.getByRole('tab', { name: /已完成/ }))
    await waitFor(() => expect(lastQuery()).toEqual({ status: 'completed', limit: 20, offset: 0 }))
  })

  it('收到訂單事件時背景重讀本頁，超出範圍時退到最後一頁', async () => {
    const { push } = renderWith({ paid: 21 })
    await screen.findByText(ORDER.orderNo)
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(lastQuery().offset).toBe(20))
    await screen.findByText(ORDER.orderNo)

    push({ paid: 21 })
    await waitFor(() => expect(ordersApi.list.mock.lastCall[1]).toEqual({ silent: true }))

    push({ paid: 20 })
    await waitFor(() => expect(lastQuery().offset).toBe(0))
    expect(screen.queryByRole('button', { name: '下一頁' })).not.toBeInTheDocument()
  })
})
