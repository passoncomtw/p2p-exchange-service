import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { AxiosError } from 'axios'
import 'src/i18n'
import { ordersApi } from 'src/apis/orders'
import notificationReducer from 'console-web/slices/notificationSlice'
import OrderListScreen from '.'

vi.mock('src/apis/orders', () => ({
  ordersApi: { list: vi.fn(), detail: vi.fn(), remind: vi.fn(), forceCancel: vi.fn() },
}))
vi.mock('src/hooks/useBackendWebSocket', () => ({ useBackendWebSocket: () => {} }))

const REMIND = '再次通知商家'
const FORCE_CANCEL = '強制取消，數量退回掛單'
const CONFIRM = '確認強制取消'

const MATCHED = {
  id: 7,
  orderNo: 'P2P0007',
  listingId: 1,
  sellerId: 3,
  buyerId: 4,
  status: 'matched',
  fiatAmount: '300',
  cryptoAmount: '10',
  paidAmount: null,
  releasableAmount: null,
  releasedAmount: null,
  releaseDeadline: null,
  releaseOverdue: false,
  remindedAt: null,
  createdAt: '2026-12-09T02:00:00Z',
}
const OVERDUE = {
  ...MATCHED, status: 'paid', paidAmount: '299', releasableAmount: '9.96', releaseOverdue: true,
  releaseDeadline: '2026-12-09T02:20:00Z', remindedAt: '2026-12-09T02:30:00Z',
}

const apiError = (status, message) => new AxiosError(message, 'ERR_BAD_REQUEST', {}, null, {
  status, data: { code: status, message }, headers: {}, config: {},
})

const renderScreen = ({ order = MATCHED, role = 'super', path = '/orders', total = 1 } = {}) => {
  ordersApi.list.mockResolvedValue({ list: [order], total })
  ordersApi.detail.mockResolvedValue({ ...order, logs: [], reminders: [] })
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(
    <Provider store={store}>
      <MemoryRouter initialEntries={[path]}><OrderListScreen /></MemoryRouter>
    </Provider>,
  )
  return store
}

const openDetail = async () => {
  fireEvent.click(await screen.findByRole('button', { name: '查看' }))
  const drawer = within(await screen.findByRole('dialog', { name: MATCHED.orderNo }))
  await drawer.findByRole('region', { name: '處理紀錄' })
  return drawer
}

const messages = (store) => JSON.stringify(store.getState().notification)

describe('營運訂單管理', () => {
  afterEach(() => vi.clearAllMocks())

  it('分頁送出 tab 參數，換頁帶 offset', async () => {
    renderScreen({ total: 45 })
    await screen.findByText(MATCHED.orderNo)
    expect(ordersApi.list).toHaveBeenLastCalledWith({ limit: 20, offset: 0 })

    for (const [label, tab] of [['待付款', 'matched'], ['待放行', 'paid'], ['放行逾時', 'overdue'], ['已完成', 'completed'], ['已取消', 'cancelled'], ['逾時取消', 'timeout']]) {
      fireEvent.click(screen.getByRole('tab', { name: label }))
      await waitFor(() => expect(ordersApi.list).toHaveBeenLastCalledWith({ tab, limit: 20, offset: 0 }))
    }

    await screen.findByText('共 45 筆・第 1 頁')
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(ordersApi.list).toHaveBeenLastCalledWith({ tab: 'timeout', limit: 20, offset: 20 }))
  })

  it('列表顯示後端的賣方與買方名稱與實付金額，缺少名稱時退回使用者 ID', async () => {
    ordersApi.list.mockResolvedValue({
      list: [
        { ...OVERDUE, sellerName: '王大明商行', buyerName: '091****678', paidAmount: '299' },
        { ...MATCHED, id: 8, orderNo: 'P2P0008' },
      ],
      total: 2,
    })
    ordersApi.detail.mockResolvedValue({})
    const store = configureStore({ reducer: { auth: () => ({ role: 'cs' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><OrderListScreen /></MemoryRouter></Provider>)
    const named = (await screen.findByText(OVERDUE.orderNo)).closest('tr')
    expect(within(named).getByText('王大明商行')).toBeInTheDocument()
    expect(within(named).getByText('091****678')).toBeInTheDocument()
    expect(within(named).getByText(/299/)).toBeInTheDocument()
    const fallback = screen.getByText('P2P0008').closest('tr')
    expect(within(fallback).getByText('#3')).toBeInTheDocument()
    expect(within(fallback).getByText('#4')).toBeInTheDocument()
  })

  it('網址帶 tab=overdue 時直接查放行逾時', async () => {
    renderScreen({ path: '/orders?tab=overdue' })
    await waitFor(() => expect(ordersApi.list).toHaveBeenCalledWith({ tab: 'overdue', limit: 20, offset: 0 }))
  })

  it('超級管理員強制取消：原因必填、上限 100 字、送出中停用', async () => {
    let finish
    ordersApi.forceCancel.mockReturnValue(new Promise((resolve) => { finish = resolve }))
    renderScreen()
    const drawer = await openDetail()
    fireEvent.click(drawer.getByRole('button', { name: FORCE_CANCEL }))
    const dialog = within(await screen.findByRole('dialog', { name: /強制取消訂單/ }))
    const confirm = dialog.getByRole('button', { name: CONFIRM })
    const reason = dialog.getByRole('textbox', { name: /取消原因/ })

    expect(confirm).toBeDisabled()
    fireEvent.change(reason, { target: { value: '   ' } })
    expect(confirm).toBeDisabled()
    fireEvent.change(reason, { target: { value: '字'.repeat(101) } })
    expect(confirm).toBeDisabled()
    fireEvent.change(reason, { target: { value: ' 買方無法付款 ' } })
    fireEvent.click(confirm)
    fireEvent.click(confirm)

    expect(confirm).toBeDisabled()
    expect(ordersApi.forceCancel).toHaveBeenCalledTimes(1)
    expect(ordersApi.forceCancel).toHaveBeenCalledWith(MATCHED.id, '買方無法付款')
    finish()
    await waitFor(() => expect(ordersApi.list).toHaveBeenCalledTimes(2))
    expect(ordersApi.detail).toHaveBeenCalledTimes(2)
  })

  it.each([409, 429])('強制取消回 %i 時顯示後端訊息並重新載入', async (status) => {
    ordersApi.forceCancel.mockRejectedValue(apiError(status, '後端拒絕原因'))
    const store = renderScreen()
    const drawer = await openDetail()
    fireEvent.click(drawer.getByRole('button', { name: FORCE_CANCEL }))
    const dialog = within(await screen.findByRole('dialog', { name: /強制取消訂單/ }))
    fireEvent.change(dialog.getByRole('textbox', { name: /取消原因/ }), { target: { value: '原因' } })
    fireEvent.click(dialog.getByRole('button', { name: CONFIRM }))

    await waitFor(() => expect(messages(store)).toContain('後端拒絕原因'))
    await waitFor(() => expect(ordersApi.detail).toHaveBeenCalledTimes(2))
    expect(ordersApi.list).toHaveBeenCalledTimes(2)
  })

  it.each([
    ['cs', MATCHED, FORCE_CANCEL],
    ['super', OVERDUE, FORCE_CANCEL],
    ['super', MATCHED, REMIND],
    ['super', { ...OVERDUE, releaseOverdue: false }, REMIND],
    ['finance', OVERDUE, REMIND],
  ])('角色 %s、訂單 %o 不顯示「%s」', async (role, order, name) => {
    renderScreen({ role, order })
    const drawer = await openDetail()
    expect(drawer.queryByRole('button', { name })).not.toBeInTheDocument()
  })

  it('放行逾時可催辦，顯示最後催辦時間；409 顯示後端訊息', async () => {
    ordersApi.remind.mockRejectedValue(apiError(409, '5 分鐘內已催辦'))
    const store = renderScreen({ role: 'cs', order: OVERDUE })
    const drawer = await openDetail()
    expect(drawer.getByText('最後催辦時間').nextSibling).toHaveTextContent(new Date(OVERDUE.remindedAt).toLocaleString())

    fireEvent.click(drawer.getByRole('button', { name: REMIND }))

    await waitFor(() => expect(messages(store)).toContain('5 分鐘內已催辦'))
    expect(ordersApi.remind).toHaveBeenCalledWith(OVERDUE.id)
    await waitFor(() => expect(ordersApi.detail).toHaveBeenCalledTimes(2))
  })
})
