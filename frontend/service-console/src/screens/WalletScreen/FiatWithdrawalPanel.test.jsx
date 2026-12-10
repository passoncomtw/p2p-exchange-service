import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { AxiosError } from 'axios'
import 'src/i18n'
import { fiatWithdrawalsApi } from 'src/apis/fiatWithdrawals'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import notificationReducer from 'console-web/slices/notificationSlice'
import { FiatWithdrawalPanel } from './FiatWithdrawalPanel'

vi.mock('src/apis/fiatWithdrawals', () => ({
  fiatWithdrawalsApi: { list: vi.fn(), approve: vi.fn(), reject: vi.fn() },
}))

vi.mock('src/hooks/useBackendWebSocket', () => ({ useBackendWebSocket: vi.fn() }))

const PENDING = {
  id: 31, userId: 12, currency: 'TWD', amount: '1000.00', bankCode: '004', bankAccount: '123456789012',
  accountName: '王小明', status: 'pending', reviewedBy: null, rejectReason: null, createdAt: '2026-12-09T03:00:00Z',
}
const REJECTED = { ...PENDING, id: 32, status: 'rejected', reviewedBy: 2, rejectReason: '戶名不符' }

const renderPanel = ({ rows = [PENDING], canOperate = true, total = rows.length } = {}) => {
  fiatWithdrawalsApi.list.mockResolvedValue({ list: rows, total })
  const store = configureStore({ reducer: { notification: notificationReducer } })
  render(<Provider store={store}><FiatWithdrawalPanel canOperate={canOperate} /></Provider>)
  return store
}

const messages = (store) => JSON.stringify(store.getState().notification)

describe('法幣提領審核', () => {
  afterEach(() => vi.clearAllMocks())

  it('預設查詢待審核，切換狀態與換頁帶對應參數', async () => {
    renderPanel({ total: 45 })
    await screen.findByText('123456789012')
    expect(fiatWithdrawalsApi.list).toHaveBeenLastCalledWith({ status: 'pending', limit: 20, offset: 0 })

    for (const [label, status] of [['已核可', 'approved'], ['全部', 'all'], ['待審核', 'pending']]) {
      fireEvent.click(screen.getByRole('tab', { name: label }))
      await waitFor(() => expect(fiatWithdrawalsApi.list).toHaveBeenLastCalledWith({ status, limit: 20, offset: 0 }))
    }

    fireEvent.click(await screen.findByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(fiatWithdrawalsApi.list).toHaveBeenLastCalledWith({ status: 'pending', limit: 20, offset: 20 }))
  })

  it('只有待審核且有操作權限時顯示核可與駁回；已駁回顯示原因與審核人', async () => {
    renderPanel({ rows: [PENDING, REJECTED] })
    await screen.findByText('戶名不符')
    expect(screen.getAllByRole('button', { name: '核可' })).toHaveLength(1)
    expect(screen.getAllByRole('button', { name: '駁回' })).toHaveLength(1)
    expect(screen.getByText('#2')).toBeInTheDocument()
  })

  it('沒有操作權限時不顯示核可與駁回', async () => {
    renderPanel({ canOperate: false })
    await screen.findByText('123456789012')
    expect(screen.queryByRole('button', { name: '核可' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '駁回' })).not.toBeInTheDocument()
  })

  it('收到法幣提領建立事件時重新載入，其他事件不動作', async () => {
    renderPanel()
    await screen.findByText('123456789012')
    const [onMessage] = useBackendWebSocket.mock.calls.at(-1)
    act(() => onMessage({ type: 'order.status.changed' }))
    expect(fiatWithdrawalsApi.list).toHaveBeenCalledTimes(1)
    act(() => onMessage({ type: 'fiat.withdrawal.created' }))
    await waitFor(() => expect(fiatWithdrawalsApi.list).toHaveBeenCalledTimes(2))
  })

  it('核可需在確認視窗再次確認匯款資訊，送出後提示並重新載入', async () => {
    fiatWithdrawalsApi.approve.mockResolvedValue({})
    const store = renderPanel()
    fireEvent.click(await screen.findByRole('button', { name: '核可' }))
    const dialog = within(await screen.findByRole('dialog'))
    expect(dialog.getByText('123456789012')).toBeInTheDocument()
    expect(fiatWithdrawalsApi.approve).not.toHaveBeenCalled()
    fireEvent.click(dialog.getByRole('button', { name: '核可' }))
    await waitFor(() => expect(fiatWithdrawalsApi.approve).toHaveBeenCalledWith(PENDING.id))
    await waitFor(() => expect(fiatWithdrawalsApi.list).toHaveBeenCalledTimes(2))
    expect(messages(store)).toContain('已核可法幣提領 #31')
  })

  it('駁回送出去除前後空白的原因', async () => {
    fiatWithdrawalsApi.reject.mockResolvedValue({})
    renderPanel()
    fireEvent.click(await screen.findByRole('button', { name: '駁回' }))
    const dialog = within(await screen.findByRole('dialog'))
    const confirm = dialog.getByRole('button', { name: '確認駁回' })
    expect(confirm).toBeDisabled()
    fireEvent.change(dialog.getByLabelText(/駁回原因/), { target: { value: ' 戶名不符 ' } })
    fireEvent.click(confirm)
    await waitFor(() => expect(fiatWithdrawalsApi.reject).toHaveBeenCalledWith(PENDING.id, '戶名不符'))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })

  it('他人已先審核的 409 顯示後端訊息並重新載入', async () => {
    fiatWithdrawalsApi.approve.mockRejectedValue(new AxiosError('conflict', 'ERR_BAD_REQUEST', {}, null, {
      status: 409, data: { code: 409, message: '此申請已審核完畢' }, headers: {}, config: {},
    }))
    const store = renderPanel()
    fireEvent.click(await screen.findByRole('button', { name: '核可' }))
    fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '核可' }))
    await waitFor(() => expect(messages(store)).toContain('此申請已審核完畢'))
    await waitFor(() => expect(fiatWithdrawalsApi.list).toHaveBeenCalledTimes(2))
  })
})
