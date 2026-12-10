import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { AxiosError } from 'axios'
import 'src/i18n'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import { settingsApi } from 'src/apis/settings'
import notificationReducer from 'console-web/slices/notificationSlice'
import WalletScreen from '.'

vi.mock('src/apis/deposits', () => ({
  depositsApi: { listCrypto: vi.fn(async () => ({ list: [], total: 3 })), listFiat: vi.fn(async () => ({ list: [], total: 2 })) },
}))
vi.mock('src/apis/settings', () => ({ settingsApi: { get: vi.fn(async () => ({ withdrawAutoApproveThreshold: '100' })) } }))
vi.mock('src/apis/cryptoWithdrawals', () => ({
  cryptoWithdrawalsApi: { list: vi.fn(), approve: vi.fn(), reject: vi.fn() },
}))

const PENDING = {
  id: 7, orderNo: 'CW0007', userId: 12, username: '0912345678', amount: '150', fee: '1', receiveAmount: '149',
  toAddress: 'TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf', status: 'pending_review', approvalMode: null,
  reviewerName: null, reviewedAt: null, rejectReason: null, txHash: null, createdAt: '2026-12-09T03:00:00Z', confirmedAt: null,
}
const APPROVED = { ...PENDING, id: 8, orderNo: 'CW0008', status: 'approved', approvalMode: 'manual', reviewerName: '財務王小明', reviewedAt: '2026-12-09T04:00:00Z' }

const apiError = (status, message) => new AxiosError(message, 'ERR_BAD_REQUEST', {}, null, {
  status, data: { code: status, message }, headers: {}, config: {},
})

const renderScreen = ({ rows = [PENDING], role = 'finance', total = rows.length } = {}) => {
  cryptoWithdrawalsApi.list.mockResolvedValue({ list: rows, total })
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(
    <Provider store={store}>
      <MemoryRouter><WalletScreen /></MemoryRouter>
    </Provider>,
  )
  return store
}

const approveInDialog = async () => {
  fireEvent.click(await screen.findByRole('button', { name: '通過下發' }))
  const confirm = within(await screen.findByRole('dialog')).getByRole('button', { name: '確認通過' })
  fireEvent.click(confirm)
  return confirm
}

const listCalls = () => cryptoWithdrawalsApi.list.mock.calls.filter(([params]) => params.tab === 'all')

const messages = (store) => JSON.stringify(store.getState().notification)

describe('營運下發列表', () => {
  afterEach(() => vi.clearAllMocks())

  it('預設下發列表，以單一表格查詢全部下發並分頁；分類只剩充值列表與下發列表', async () => {
    renderScreen({ total: 45 })
    await screen.findByText(PENDING.orderNo)
    expect(cryptoWithdrawalsApi.list).toHaveBeenCalledWith({ tab: 'all', limit: 20, offset: 0 })
    await waitFor(() => expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['充值列表5', '下發列表45']))
    expect(cryptoWithdrawalsApi.list).toHaveBeenCalledWith({ tab: 'pending_review', limit: 1, offset: 0 })
    expect(screen.queryByText('法幣提領')).not.toBeInTheDocument()

    await screen.findByText('第 1 頁')
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(cryptoWithdrawalsApi.list).toHaveBeenLastCalledWith({ tab: 'all', limit: 20, offset: 20 }))
  })

  it('舊網址的 tab=fiatWithdraw 回到下發列表', async () => {
    cryptoWithdrawalsApi.list.mockResolvedValue({ list: [PENDING], total: 1 })
    const store = configureStore({ reducer: { auth: () => ({ role: 'finance' }), notification: notificationReducer } })
    render(<Provider store={store}><MemoryRouter initialEntries={['/wallet?tab=fiatWithdraw']}><WalletScreen /></MemoryRouter></Provider>)
    expect(await screen.findByText(PENDING.orderNo)).toBeInTheDocument()
  })

  it('欄位依設計稿，不含手續費與預估到帳；超級管理員的說明帶入自動通過門檻', async () => {
    renderScreen({ role: 'super' })
    const row = (await screen.findByText(PENDING.orderNo)).closest('tr')
    expect(screen.getAllByRole('columnheader').map((cell) => cell.textContent))
      .toEqual(['下發單號', '申請方', '地址（TRC20）', '數量 USDT', '申請時間', '狀態', '操作'])
    expect([...row.cells][1]).toHaveTextContent(PENDING.username)
    expect(await screen.findByText(/100 USDT 以下自動通過/)).toHaveTextContent('下發時扣平台手續費與鏈上網路費；駁回則全額退回可用。')
  })

  it('財務無法查詢系統設定，門檻顯示 —', async () => {
    renderScreen()
    await screen.findByText(PENDING.orderNo)
    expect(screen.getByText(/— USDT 以下自動通過/)).toBeInTheDocument()
    expect(settingsApi.get).not.toHaveBeenCalled()
  })

  it('地址縮短顯示，滑過可看完整地址，不提供複製鈕', async () => {
    renderScreen()
    const row = within((await screen.findByText(PENDING.orderNo)).closest('tr'))
    expect(row.getByText('TXYZop…AeBf').closest('[title]')).toHaveAttribute('title', PENDING.toAddress)
    expect(row.queryByRole('button', { name: '複製完整地址' })).not.toBeInTheDocument()
  })

  it.each([
    [{ status: 'confirmed', approvalMode: 'auto' }, '小額自動通過'],
    [{ status: 'confirmed', approvalMode: 'manual' }, '已下發'],
    [{ status: 'sending', approvalMode: 'auto' }, '小額自動通過'],
    [{ status: 'failed', approvalMode: 'auto' }, '出金失敗'],
    [{ status: 'rejected', approvalMode: 'manual', rejectReason: '地址有誤' }, '已駁回'],
  ])('狀態 %o 顯示「%s」，不附審核方式與駁回原因', async (state, label) => {
    renderScreen({ rows: [{ ...PENDING, ...state }] })
    const row = (await screen.findByText(PENDING.orderNo)).closest('tr')
    expect([...row.cells][5].textContent).toBe(label)
  })

  it('核可前以對話框顯示手續費、預估到帳與完整地址，取消不送出', async () => {
    renderScreen()
    fireEvent.click(await screen.findByRole('button', { name: '通過下發' }))
    const dialog = within(await screen.findByRole('dialog'))
    expect(dialog.getByText('1.00')).toBeInTheDocument()
    expect(dialog.getByText('149.00')).toBeInTheDocument()
    expect(dialog.getByText(PENDING.toAddress)).toBeInTheDocument()
    fireEvent.click(dialog.getByRole('button', { name: '取消' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(cryptoWithdrawalsApi.approve).not.toHaveBeenCalled()
  })

  it.each(['super', 'finance'])('%s 對待審核單顯示通過與駁回，其他狀態不顯示', async (role) => {
    renderScreen({ rows: [PENDING, APPROVED], role })
    await screen.findByText(PENDING.orderNo)
    expect(screen.getAllByRole('button', { name: '通過下發' })).toHaveLength(1)
    expect(screen.getAllByRole('button', { name: '駁回' })).toHaveLength(1)
  })

  it('客服沒有操作權限時不顯示通過與駁回', async () => {
    renderScreen({ role: 'cs' })
    await screen.findByText(PENDING.orderNo)
    expect(screen.queryByRole('button', { name: '通過下發' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '駁回' })).not.toBeInTheDocument()
  })

  it('通過後送出請求、提示並重新載入', async () => {
    cryptoWithdrawalsApi.approve.mockResolvedValue({})
    const store = renderScreen()
    await approveInDialog()
    await waitFor(() => expect(cryptoWithdrawalsApi.approve).toHaveBeenCalledWith(PENDING.id))
    await waitFor(() => expect(listCalls()).toHaveLength(2))
    expect(messages(store)).toContain('已通過下發 CW0007')
  })

  it('通過送出中停用按鈕，避免重複送出', async () => {
    let resolve
    cryptoWithdrawalsApi.approve.mockReturnValue(new Promise((r) => { resolve = r }))
    renderScreen()
    const confirm = await approveInDialog()
    await waitFor(() => expect(confirm).toBeDisabled())
    fireEvent.click(confirm)
    expect(cryptoWithdrawalsApi.approve).toHaveBeenCalledTimes(1)
    resolve({})
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('駁回原因必填，空白不可送出', async () => {
    renderScreen()
    fireEvent.click(await screen.findByRole('button', { name: '駁回' }))
    const dialog = within(await screen.findByRole('dialog'))
    const confirm = dialog.getByRole('button', { name: '確認駁回' })
    expect(confirm).toBeDisabled()
    fireEvent.change(dialog.getByLabelText(/駁回原因/), { target: { value: '   ' } })
    expect(confirm).toBeDisabled()
    fireEvent.change(dialog.getByLabelText(/駁回原因/), { target: { value: 'x'.repeat(101) } })
    expect(confirm).toBeDisabled()
    expect(cryptoWithdrawalsApi.reject).not.toHaveBeenCalled()
  })

  it('駁回送出去除前後空白的原因，送出中不可重複送出', async () => {
    let resolve
    cryptoWithdrawalsApi.reject.mockReturnValue(new Promise((r) => { resolve = r }))
    renderScreen()
    fireEvent.click(await screen.findByRole('button', { name: '駁回' }))
    const dialog = within(await screen.findByRole('dialog'))
    fireEvent.change(dialog.getByLabelText(/駁回原因/), { target: { value: ' 收款地址有誤 ' } })
    const confirm = dialog.getByRole('button', { name: '確認駁回' })
    fireEvent.click(confirm)
    await waitFor(() => expect(confirm).toBeDisabled())
    fireEvent.click(confirm)
    expect(cryptoWithdrawalsApi.reject).toHaveBeenCalledTimes(1)
    expect(cryptoWithdrawalsApi.reject).toHaveBeenCalledWith(PENDING.id, '收款地址有誤')
    resolve({})
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('他人已先審核的 409 顯示後端訊息並重新載入', async () => {
    cryptoWithdrawalsApi.approve.mockRejectedValue(apiError(409, '提幣已被審核，請重新整理'))
    const store = renderScreen()
    await approveInDialog()
    await waitFor(() => expect(messages(store)).toContain('提幣已被審核，請重新整理'))
    await waitFor(() => expect(listCalls()).toHaveLength(2))
  })
})
