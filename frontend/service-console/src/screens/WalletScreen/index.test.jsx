import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { AxiosError } from 'axios'
import 'src/i18n'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import notificationReducer from 'console-web/slices/notificationSlice'
import WalletScreen from '.'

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

const messages = (store) => JSON.stringify(store.getState().notification)

describe('營運下發列表', () => {
  afterEach(() => vi.clearAllMocks())

  it('分頁籤送出 tab 參數並預設待審核，換頁帶 offset', async () => {
    renderScreen({ total: 45 })
    await screen.findByText(PENDING.orderNo)
    expect(cryptoWithdrawalsApi.list).toHaveBeenLastCalledWith({ tab: 'pending_review', limit: 20, offset: 0 })

    for (const [label, tab] of [['自動通過', 'auto'], ['已處理', 'processed'], ['全部', 'all'], ['待審核', 'pending_review']]) {
      fireEvent.click(screen.getByRole('tab', { name: label }))
      await waitFor(() => expect(cryptoWithdrawalsApi.list).toHaveBeenLastCalledWith({ tab, limit: 20, offset: 0 }))
    }

    await screen.findByText('共 45 筆・第 1 頁')
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(cryptoWithdrawalsApi.list).toHaveBeenLastCalledWith({ tab: 'pending_review', limit: 20, offset: 20 }))
  })

  it.each(['super', 'finance'])('%s 對待審核單顯示通過與駁回，其他狀態不顯示', async (role) => {
    renderScreen({ rows: [PENDING, APPROVED], role })
    await screen.findByText(PENDING.orderNo)
    expect(screen.getAllByRole('button', { name: '通過出金' })).toHaveLength(1)
    expect(screen.getAllByRole('button', { name: '駁回' })).toHaveLength(1)
    expect(screen.getByText('財務王小明', { exact: false })).toBeInTheDocument()
    expect(screen.getByText('人工通過')).toBeInTheDocument()
  })

  it('客服沒有操作權限時不顯示通過與駁回', async () => {
    renderScreen({ role: 'cs' })
    await screen.findByText(PENDING.orderNo)
    expect(screen.queryByRole('button', { name: '通過出金' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '駁回' })).not.toBeInTheDocument()
  })

  it('通過後送出請求、提示並重新載入', async () => {
    cryptoWithdrawalsApi.approve.mockResolvedValue({})
    const store = renderScreen()
    fireEvent.click(await screen.findByRole('button', { name: '通過出金' }))
    await waitFor(() => expect(cryptoWithdrawalsApi.approve).toHaveBeenCalledWith(PENDING.id))
    await waitFor(() => expect(cryptoWithdrawalsApi.list).toHaveBeenCalledTimes(2))
    expect(messages(store)).toContain('已通過下發 CW0007')
  })

  it('通過送出中停用按鈕，避免重複送出', async () => {
    let resolve
    cryptoWithdrawalsApi.approve.mockReturnValue(new Promise((r) => { resolve = r }))
    renderScreen()
    const button = await screen.findByRole('button', { name: '通過出金' })
    fireEvent.click(button)
    await waitFor(() => expect(button).toBeDisabled())
    fireEvent.click(button)
    expect(cryptoWithdrawalsApi.approve).toHaveBeenCalledTimes(1)
    resolve({})
    await waitFor(() => expect(button).not.toBeDisabled())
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
    fireEvent.click(await screen.findByRole('button', { name: '通過出金' }))
    await waitFor(() => expect(messages(store)).toContain('提幣已被審核，請重新整理'))
    await waitFor(() => expect(cryptoWithdrawalsApi.list).toHaveBeenCalledTimes(2))
  })
})
