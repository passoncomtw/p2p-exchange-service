import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { ordersApi } from 'src/apis/orders'
import notificationReducer from 'console-web/slices/notificationSlice'
import { formatTime } from 'src/utils/records'
import OrderListScreen from '.'

vi.mock('src/apis/orders', () => ({
  ordersApi: { list: vi.fn(), summary: vi.fn(), get: vi.fn(), logs: vi.fn(), confirm: vi.fn() },
}))

const RELEASE = '確認收款並放行'
const CONFIRM = '確認放行'
const SHORT_NOTICE = /買家少付/

const ORDER = {
  id: 5,
  orderNo: 'P2P0005',
  listingId: 1,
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
const DETAIL = { ...ORDER, paymentMethod: 'atm', gatewayTradeNo: '2612090001' }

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

const renderScreen = async (order = ORDER, detail = DETAIL) => {
  ordersApi.list.mockResolvedValue([order])
  ordersApi.get.mockResolvedValue(detail)
  ordersApi.logs.mockResolvedValue({ list: [] })
  const view = renderWith({ [order.status]: 1 })
  await screen.findByText(order.orderNo)
  return view
}

const openReleaseDialog = async () => {
  fireEvent.click(screen.getByRole('button', { name: RELEASE }))
  const dialog = await screen.findByRole('dialog')
  await waitFor(() => expect(within(dialog).getByText('2612090001')).toBeInTheDocument())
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

  it('確認視窗顯示預計放行數量與實付金額，少付時提示', async () => {
    await renderScreen()
    const dialog = await openReleaseDialog()

    expect(dialog.getByText('NT$ 299')).toBeInTheDocument()
    expect(dialog.getByText('9.96 USDT')).toBeInTheDocument()
    expect(dialog.getByText(SHORT_NOTICE)).toHaveTextContent('9.96')
  })

  it('足額付款不出現少付提示', async () => {
    const full = { paidAmount: '300', releasableAmount: '10' }
    await renderScreen({ ...ORDER, ...full }, { ...DETAIL, ...full })
    const dialog = await openReleaseDialog()

    expect(dialog.queryByText(SHORT_NOTICE)).not.toBeInTheDocument()
  })

  it('null 欄位顯示「—」', async () => {
    const empty = { status: 'matched', paidAmount: null, releasableAmount: null }
    await renderScreen({ ...ORDER, ...empty }, { ...DETAIL, ...empty, paymentMethod: null, gatewayTradeNo: null })
    fireEvent.click(screen.getByRole('tab', { name: /待買家付款/ }))
    fireEvent.click(await screen.findByRole('button', { name: '詳情' }))
    const drawer = within(await screen.findByRole('dialog', { name: ORDER.orderNo }))
    await waitFor(() => expect(ordersApi.get).toHaveBeenCalled())

    for (const label of ['付款方式', '綠界交易編號', '實付金額 TWD', '預計放行 USDT']) {
      expect(drawer.getByText(label).nextSibling).toHaveTextContent('—')
    }
  })

  it('後端標記逾時者顯示「待放行・已逾時」，有催辦時間顯示「營運已催辦」', async () => {
    await renderScreen({ ...ORDER, releaseOverdue: true, remindedAt: '2026-12-09T02:30:00Z' })

    expect(screen.getByText('待放行・已逾時')).toBeInTheDocument()
    expect(screen.getByText('營運已催辦')).toBeInTheDocument()
  })

  it('未逾時且未催辦不顯示逾時與催辦標示', async () => {
    await renderScreen({ ...ORDER, paidAt: '2020-01-01T00:00:00Z', releaseOverdue: false, remindedAt: null })

    expect(screen.queryByText('待放行・已逾時')).not.toBeInTheDocument()
    expect(screen.queryByText('營運已催辦')).not.toBeInTheDocument()
  })
  const openDetail = async (order, detail) => {
    await renderScreen(order, detail)
    fireEvent.click(screen.getByRole('tab', { name: /全部/ }))
    fireEvent.click(await screen.findByRole('button', { name: '詳情' }))
    const drawer = within(await screen.findByRole('dialog', { name: ORDER.orderNo }))
    await waitFor(() => expect(ordersApi.get).toHaveBeenCalled())
    return drawer
  }

  it('詳情顯示付款時間與放行期限', async () => {
    const times = { paidAt: '2026-12-09T02:10:00Z', releaseDeadline: '2026-12-09T02:40:00Z' }
    const drawer = await openDetail({ ...ORDER, ...times }, { ...DETAIL, ...times })

    expect(drawer.getByText('付款時間').nextSibling).toHaveTextContent(formatTime(times.paidAt))
    expect(drawer.getByText('放行期限').nextSibling).toHaveTextContent(formatTime(times.releaseDeadline))
    expect(drawer.queryByText('付款期限')).not.toBeInTheDocument()
    expect(drawer.queryByText('取消原因')).not.toBeInTheDocument()
  })

  it('已取消訂單顯示取消時間與原因', async () => {
    const cancelled = { status: 'cancelled', releasableAmount: null, cancelledAt: '2026-12-09T02:20:00Z', cancelReason: '買方無法付款' }
    const drawer = await openDetail({ ...ORDER, ...cancelled }, { ...DETAIL, ...cancelled })

    expect(drawer.getByText('取消時間').nextSibling).toHaveTextContent(formatTime(cancelled.cancelledAt))
    expect(drawer.getByText('取消原因').nextSibling).toHaveTextContent('買方無法付款')
    expect(drawer.queryByText('放行期限')).not.toBeInTheDocument()
  })

  it('待付款訂單顯示付款期限', async () => {
    const matched = { status: 'matched', paidAmount: null, releasableAmount: null, paymentDeadline: '2026-12-09T02:15:00Z' }
    const drawer = await openDetail({ ...ORDER, ...matched }, { ...DETAIL, ...matched })

    expect(drawer.getByText('付款期限').nextSibling).toHaveTextContent(formatTime(matched.paymentDeadline))
  })
})

describe('商戶訂單分頁', () => {
  beforeEach(() => ordersApi.list.mockResolvedValue([ORDER]))
  afterEach(() => vi.clearAllMocks())

  const lastQuery = () => ordersApi.list.mock.lastCall[0]

  it('分頁數量取自彙總，列表只查目前分頁的狀態', async () => {
    renderWith({ matched: 3, paid: 45, completed: 7, cancelled: 2 })
    await screen.findByText(ORDER.orderNo)

    expect(screen.getByRole('tab', { name: /待放行\s*45/ })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: /待買家付款\s*3/ })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: /全部\s*57/ })).toBeInTheDocument()
    expect(lastQuery()).toEqual({ status: 'paid', limit: 20, offset: 0 })

    fireEvent.click(screen.getByRole('tab', { name: /全部/ }))
    await waitFor(() => expect(lastQuery()).toEqual({ status: undefined, limit: 20, offset: 0 }))
  })

  it('換頁查詢下一段，切換分頁回到第一頁', async () => {
    renderWith({ paid: 45 })
    await screen.findByText(ORDER.orderNo)
    expect(screen.getByText('1–20 筆，共 45 筆')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(lastQuery()).toEqual({ status: 'paid', limit: 20, offset: 20 }))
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
