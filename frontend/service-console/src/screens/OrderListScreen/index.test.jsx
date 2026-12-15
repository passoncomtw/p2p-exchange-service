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
const FORCE_CANCEL_BUY = '強制取消，退回使用者可用'
const CONFIRM = '確認強制取消'

const MATCHED = {
  id: 7,
  orderNo: 'P2P0007',
  listingId: 1,
  listingType: 'sell',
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

  it('逐批抓取後在前端以狀態與掛單類型分頁計數、篩選，每頁 20 筆', async () => {
    const orders = Array.from({ length: 25 }, (_, i) => ({ ...MATCHED, id: i + 1, orderNo: `P2P${1000 + i}` }))
    ordersApi.list.mockResolvedValue({
      list: [...orders, { ...OVERDUE, id: 90, orderNo: 'P2P0090', listingType: 'buy' }, { ...MATCHED, id: 91, orderNo: 'P2P0091', status: 'completed' }],
      total: 27,
    })
    const store = configureStore({ reducer: { auth: () => ({ role: 'cs' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><OrderListScreen /></MemoryRouter></Provider>)
    await screen.findByText('P2P1000')
    expect(ordersApi.list).toHaveBeenCalledWith({ limit: 100, offset: 0 })
    const tabsOf = (name) => within(screen.getByRole('tablist', { name })).getAllByRole('tab').map((tab) => tab.textContent)
    expect(tabsOf('訂單狀態')).toEqual(['全部27', '待放行0', '放行逾時1', '已完成1', '已取消0'])
    expect(tabsOf('訂單掛單類型')).toEqual(['全部類型27', '賣幣26', '買幣1'])
    expect(screen.getAllByRole('row')).toHaveLength(21)

    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    expect(screen.getAllByRole('row')).toHaveLength(8)

    fireEvent.click(screen.getByRole('tab', { name: /^買幣/ }))
    expect(tabsOf('訂單狀態')).toEqual(['全部1', '待放行0', '放行逾時1', '已完成0', '已取消0'])
    expect(screen.getByText('P2P0090')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '下一頁' })).not.toBeInTheDocument()
    expect(ordersApi.list).toHaveBeenCalledTimes(1)
  })

  it('待付款與逾時取消只出現在全部，以實際狀態標示', async () => {
    const orders = Array.from({ length: 25 }, (_, i) => ({ ...MATCHED, id: i + 1, orderNo: `P2P${1000 + i}` }))
    ordersApi.list.mockResolvedValue({
      list: [...orders, { ...OVERDUE, id: 90, orderNo: 'P2P0090', listingType: 'buy' }, { ...MATCHED, id: 91, orderNo: 'P2P0091', status: 'completed' }],
      total: 27,
    })
    const store = configureStore({ reducer: { auth: () => ({ role: 'cs' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><OrderListScreen /></MemoryRouter></Provider>)
    await screen.findByText('P2P1000')
    expect(ordersApi.list).toHaveBeenCalledWith({ limit: 100, offset: 0 })
    const tabsOf = (name) => within(screen.getByRole('tablist', { name })).getAllByRole('tab').map((tab) => tab.textContent)
    expect(tabsOf('訂單狀態')).toEqual(['全部27', '待放行0', '放行逾時1', '已完成1', '已取消0'])
    expect(tabsOf('訂單掛單類型')).toEqual(['全部類型27', '賣幣26', '買幣1'])
    expect(screen.getAllByRole('row')).toHaveLength(21)

    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    expect(screen.getAllByRole('row')).toHaveLength(8)

    fireEvent.click(screen.getByRole('tab', { name: /^買幣/ }))
    expect(tabsOf('訂單狀態')).toEqual(['全部1', '待放行0', '放行逾時1', '已完成0', '已取消0'])
    expect(screen.getByText('P2P0090')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '下一頁' })).not.toBeInTheDocument()
    expect(ordersApi.list).toHaveBeenCalledTimes(1)
  })

  it('搜尋訂單編號、商家或使用者', async () => {
    ordersApi.list.mockResolvedValue({
      list: [{ ...MATCHED, sellerName: '王大明商行' }, { ...MATCHED, id: 8, orderNo: 'P2P0008', sellerName: '收幣商行' }],
      total: 2,
    })
    const store = configureStore({ reducer: { auth: () => ({ role: 'cs' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><OrderListScreen /></MemoryRouter></Provider>)
    await screen.findByText('P2P0008')
    const search = screen.getByRole('textbox', { name: '搜尋訂單' })
    expect(search).toHaveAttribute('placeholder', '訂單編號、商家、使用者 UID')

    for (const keyword of ['p2p0008', '收幣']) {
      fireEvent.change(search, { target: { value: keyword } })
      expect(screen.getByText('P2P0008')).toBeInTheDocument()
      expect(screen.queryByText(MATCHED.orderNo)).not.toBeInTheDocument()
    }
    fireEvent.change(search, { target: { value: '#4' } })
    expect(screen.getByText(MATCHED.orderNo)).toBeInTheDocument()
    expect(screen.getByText('P2P0008')).toBeInTheDocument()
  })

  it('待放行分頁只列未逾時的 paid，放行逾時、待付款與逾時取消不列入，以實際狀態標示', async () => {
    ordersApi.list.mockResolvedValue({
      list: [
        MATCHED,
        { ...MATCHED, id: 9, orderNo: 'P2P0009', status: 'timeout' },
        { ...OVERDUE, id: 10, orderNo: 'P2P0010' },
        { ...MATCHED, id: 12, orderNo: 'P2P0012', status: 'paid' },
      ],
      total: 4,
    })
    const store = configureStore({ reducer: { auth: () => ({ role: 'cs' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><OrderListScreen /></MemoryRouter></Provider>)
    expect(within((await screen.findByText('P2P0007')).closest('tr')).getByText('待放行')).toBeInTheDocument()
    expect(within(screen.getByText('P2P0012').closest('tr')).getByText('已付款・待放行')).toBeInTheDocument()
    expect(within(screen.getByText('P2P0009').closest('tr')).getByText('逾時取消')).toBeInTheDocument()
    expect(within(screen.getByText('P2P0010').closest('tr')).getByText('待放行・已逾時')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('tab', { name: /^待放行/ }))
    expect(screen.queryByText('P2P0007')).not.toBeInTheDocument()
    expect(screen.getByText('P2P0012')).toBeInTheDocument()
    expect(screen.queryByText('P2P0009')).not.toBeInTheDocument()
    expect(screen.queryByText('P2P0010')).not.toBeInTheDocument()
  })

  it('舊網址的 tab=matched 回到全部', async () => {
    renderScreen({ path: '/orders?tab=matched' })
    await screen.findByText(MATCHED.orderNo)
    expect(screen.getByRole('tab', { name: /^全部\s*1/ })).toHaveAttribute('aria-selected', 'true')
  })

  it('依掛單類型顯示商家與使用者、類型標籤與示意的額度流向，缺少名稱時退回使用者 ID', async () => {
    ordersApi.list.mockResolvedValue({
      list: [
        { ...OVERDUE, sellerName: '王大明商行', buyerName: '091****678' },
        { ...MATCHED, id: 8, orderNo: 'P2P0008', listingType: 'buy', sellerName: '092****111', buyerName: '收幣商行' },
        { ...MATCHED, id: 11, orderNo: 'P2P0011', status: 'cancelled' },
      ],
      total: 3,
    })
    ordersApi.detail.mockResolvedValue({})
    const store = configureStore({ reducer: { auth: () => ({ role: 'cs' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><OrderListScreen /></MemoryRouter></Provider>)
    const cellsOf = (orderNo) => [...screen.getByText(orderNo).closest('tr').cells].map((cell) => cell.textContent)

    await screen.findByText(OVERDUE.orderNo)
    expect(cellsOf(OVERDUE.orderNo).slice(1, 4)).toEqual(['賣幣', '王大明商行', '091****678'])
    expect(cellsOf(OVERDUE.orderNo)[6]).toBe('商戶鎖定 → 使用者可用')
    expect(cellsOf('P2P0008').slice(1, 4)).toEqual(['買幣', '收幣商行', '092****111'])
    expect(cellsOf('P2P0008')[6]).toBe('使用者鎖定 → 商戶可用')
    expect(cellsOf('P2P0011').slice(2, 4)).toEqual(['#3', '#4'])
    expect(cellsOf('P2P0011')[6]).toBe('商戶鎖定 → 退回掛單')
  })

  it('網址帶 tab=overdue 時直接顯示放行逾時', async () => {
    renderScreen({ path: '/orders?tab=overdue', order: OVERDUE })
    await screen.findByText(OVERDUE.orderNo)
    expect(screen.getByRole('tab', { name: /^放行逾時\s*1/ })).toHaveAttribute('aria-selected', 'true')
  })

  it.each([
    ['super', 'matched'], ['super', 'paid'], ['cs', 'matched'], ['cs', 'paid'],
  ])('%s 在 %s 的訂單顯示強制取消', async (role, status) => {
    renderScreen({ role, order: { ...MATCHED, status } })
    const drawer = await openDetail()
    expect(drawer.getByRole('button', { name: FORCE_CANCEL })).toBeInTheDocument()
  })

  it('抽屜依設計稿列出欄位與處理紀錄', async () => {
    renderScreen({ order: { ...MATCHED, status: 'cancelled', price: '32.5', sellerName: '王大明商行', buyerName: '091****678' } })
    ordersApi.detail.mockResolvedValue({
      ...MATCHED,
      status: 'cancelled',
      logs: [
        { operatorType: 'buyer', toStatus: 'matched', createdAt: '2026-12-09T02:00:00Z' },
        { operatorType: 'admin', toStatus: 'cancelled', remark: '買方無法付款', createdAt: '2026-12-09T03:05:00Z' },
      ],
      reminders: [],
    })
    const drawer = await openDetail()
    const timeline = drawer.getByRole('region', { name: '處理紀錄' })
    expect(timeline).toHaveTextContent('10:00使用者下單，保留掛單 10.00 USDT')
    expect(timeline).toHaveTextContent('11:05營運取消訂單，10.00 USDT 退回掛單（買方無法付款）')
    expect(drawer.queryByText('取消原因')).not.toBeInTheDocument()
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

  it('買幣掛單的強制取消按鈕與說明為退回使用者可用，仍呼叫原本的強制取消 API', async () => {
    ordersApi.forceCancel.mockResolvedValue({})
    renderScreen({ order: { ...MATCHED, listingType: 'buy' } })
    const drawer = await openDetail()
    fireEvent.click(drawer.getByRole('button', { name: FORCE_CANCEL_BUY }))
    const dialog = within(await screen.findByRole('dialog', { name: /強制取消訂單/ }))
    expect(dialog.getByText('訂單取消後使用者鎖定的數量退回其可用餘額，無法恢復。')).toBeInTheDocument()
    fireEvent.change(dialog.getByRole('textbox', { name: /取消原因/ }), { target: { value: '原因' } })
    fireEvent.click(dialog.getByRole('button', { name: CONFIRM }))
    await waitFor(() => expect(ordersApi.forceCancel).toHaveBeenCalledWith(MATCHED.id, '原因'))
  })

  it('操作按鈕只依詳情端點的最新狀態：列表為逾時但詳情已非逾時時不顯示催辦', async () => {
    ordersApi.list.mockResolvedValue({ list: [OVERDUE], total: 1 })
    ordersApi.detail.mockResolvedValue({ ...OVERDUE, status: 'completed', releaseOverdue: false, logs: [], reminders: [] })
    const store = configureStore({ reducer: { auth: () => ({ role: 'super' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter><OrderListScreen /></MemoryRouter></Provider>)
    const drawer = await openDetail()
    expect(drawer.queryByRole('button', { name: REMIND })).not.toBeInTheDocument()
    expect(drawer.queryByRole('button', { name: FORCE_CANCEL })).not.toBeInTheDocument()
  })

  it.each([
    ['finance', MATCHED, FORCE_CANCEL],
    ['super', { ...MATCHED, status: 'completed' }, FORCE_CANCEL],
    ['super', MATCHED, REMIND],
    ['super', { ...OVERDUE, releaseOverdue: false }, REMIND],
    ['finance', OVERDUE, REMIND],
  ])('角色 %s、訂單 %o 不顯示「%s」', async (role, order, name) => {
    renderScreen({ role, order })
    const drawer = await openDetail()
    expect(drawer.queryByRole('button', { name })).not.toBeInTheDocument()
  })

  it('放行逾時可催辦，催辦紀錄併入處理紀錄；409 顯示後端訊息', async () => {
    ordersApi.remind.mockRejectedValue(apiError(409, '5 分鐘內已催辦'))
    const store = renderScreen({ role: 'cs', order: OVERDUE })
    ordersApi.detail.mockResolvedValue({ ...OVERDUE, logs: [], reminders: [{ adminName: '客服小明', createdAt: OVERDUE.remindedAt }] })
    const drawer = await openDetail()
    expect(drawer.getByRole('region', { name: '處理紀錄' })).toHaveTextContent('營運再次通知商家放行')

    fireEvent.click(drawer.getByRole('button', { name: REMIND }))

    await waitFor(() => expect(messages(store)).toContain('5 分鐘內已催辦'))
    expect(ordersApi.remind).toHaveBeenCalledWith(OVERDUE.id)
    await waitFor(() => expect(ordersApi.detail).toHaveBeenCalledTimes(2))
  })
})
