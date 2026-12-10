import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { AxiosError } from 'axios'
import 'src/i18n'
import { paymentAnomaliesApi } from 'src/apis/paymentAnomalies'
import notificationReducer from 'console-web/slices/notificationSlice'
import PaymentAnomalyScreen from '.'

vi.mock('src/apis/paymentAnomalies', () => ({ paymentAnomaliesApi: { list: vi.fn(), resolve: vi.fn() } }))

const ORDER_ANOMALY = {
  id: 1, orderId: 12, merchantTradeNo: 'O3K9ZQ2M7X1B8C4D6E0F', gatewayTradeNo: '2612091000000001',
  type: 'late_payment', amount: 3000, status: 'pending', resolvedByName: null, resolvedAt: null, resolveNote: null,
  createdAt: '2026-12-09T03:00:00Z',
}
const DEPOSIT_ANOMALY = { ...ORDER_ANOMALY, id: 2, orderId: undefined, merchantTradeNo: 'FD0001', type: 'callback_missing' }
const RESOLVED_ANOMALY = {
  ...ORDER_ANOMALY, id: 3, merchantTradeNo: 'O0000000000000000003', type: 'amount_mismatch', status: 'resolved',
  resolvedByName: '客服王小明', resolvedAt: '2026-12-09T04:00:00Z', resolveNote: '已與買方確認',
}

const apiError = (status, message) => new AxiosError(message, 'ERR_BAD_REQUEST', {}, null, {
  status, data: { code: status, message }, headers: {}, config: {},
})

const renderScreen = ({ rows = [ORDER_ANOMALY, DEPOSIT_ANOMALY], role = 'cs', total = rows.length } = {}) => {
  paymentAnomaliesApi.list.mockResolvedValue({ list: rows, total })
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(<Provider store={store}><PaymentAnomalyScreen /></Provider>)
  return store
}

const messages = (store) => JSON.stringify(store.getState().notification)
const rowOf = (text) => within(screen.getByText(text).closest('tr'))
const RESOLVE = '標記已處理'

const openResolveDialog = async (merchantTradeNo = ORDER_ANOMALY.merchantTradeNo) => {
  await screen.findByText(merchantTradeNo)
  fireEvent.click(rowOf(merchantTradeNo).getByRole('button', { name: RESOLVE }))
  return screen.findByRole('dialog')
}

describe('付款異常列表', () => {
  afterEach(() => vi.clearAllMocks())

  it('顯示異常類型、來源與處理狀態；沒有訂單編號的是信用卡充值', async () => {
    renderScreen({ rows: [ORDER_ANOMALY, DEPOSIT_ANOMALY, RESOLVED_ANOMALY] })
    const orderRow = within((await screen.findByText(ORDER_ANOMALY.merchantTradeNo)).closest('tr'))
    expect(orderRow.getByText('逾期或非有效付款')).toBeInTheDocument()
    expect(orderRow.getByText('訂單 #12')).toBeInTheDocument()
    expect(orderRow.getByText('3,000')).toBeInTheDocument()
    expect(orderRow.getByText('待處理')).toBeInTheDocument()
    const depositRow = rowOf('FD0001')
    expect(depositRow.getByText('未收到付款通知')).toBeInTheDocument()
    expect(depositRow.getByText('信用卡充值')).toBeInTheDocument()
    const resolvedRow = rowOf(RESOLVED_ANOMALY.merchantTradeNo)
    expect(resolvedRow.getByText('已處理')).toBeInTheDocument()
    expect(resolvedRow.getByText('客服王小明', { exact: false })).toBeInTheDocument()
    expect(resolvedRow.getByText('已與買方確認')).toBeInTheDocument()
  })

  it('預設待處理；切換狀態分頁與類型篩選帶對應參數並回到第一頁，換頁帶 offset', async () => {
    renderScreen({ total: 45 })
    await screen.findByText('FD0001')
    expect(paymentAnomaliesApi.list).toHaveBeenLastCalledWith({ status: 'pending', limit: 20, offset: 0 })

    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenLastCalledWith({ status: 'pending', limit: 20, offset: 20 }))

    fireEvent.click(screen.getByRole('tab', { name: '已處理' }))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenLastCalledWith({ status: 'resolved', limit: 20, offset: 0 }))
    fireEvent.click(screen.getByRole('tab', { name: '全部' }))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenLastCalledWith({ limit: 20, offset: 0 }))

    fireEvent.mouseDown(screen.getByRole('combobox', { name: '異常類型' }))
    fireEvent.click(await screen.findByRole('option', { name: '未收到付款通知' }))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenLastCalledWith({ type: 'callback_missing', limit: 20, offset: 0 }))
  })

  it('客服只能處理訂單的待處理異常，信用卡充值與已處理的不顯示按鈕', async () => {
    renderScreen({ rows: [ORDER_ANOMALY, DEPOSIT_ANOMALY, RESOLVED_ANOMALY], role: 'cs' })
    await screen.findByText('FD0001')
    expect(rowOf(ORDER_ANOMALY.merchantTradeNo).getByRole('button', { name: RESOLVE })).toBeInTheDocument()
    expect(rowOf('FD0001').queryByRole('button', { name: RESOLVE })).not.toBeInTheDocument()
    expect(rowOf(RESOLVED_ANOMALY.merchantTradeNo).queryByRole('button', { name: RESOLVE })).not.toBeInTheDocument()
  })

  it('超級管理員可處理訂單與信用卡充值的待處理異常', async () => {
    renderScreen({ rows: [ORDER_ANOMALY, DEPOSIT_ANOMALY, RESOLVED_ANOMALY], role: 'super' })
    await screen.findByText('FD0001')
    expect(screen.getAllByRole('button', { name: RESOLVE })).toHaveLength(2)
    expect(rowOf(RESOLVED_ANOMALY.merchantTradeNo).queryByRole('button', { name: RESOLVE })).not.toBeInTheDocument()
  })

  it('財務沒有訂單操作權限，不顯示按鈕', async () => {
    renderScreen({ role: 'finance' })
    await screen.findByText('FD0001')
    expect(screen.queryByRole('button', { name: RESOLVE })).not.toBeInTheDocument()
  })

  it('確認視窗說明不移動款項且無法改回；說明必填、去除空白後最多 200 字', async () => {
    renderScreen()
    const dialog = within(await openResolveDialog())
    expect(dialog.getByText(/不會移動任何款項/)).toBeInTheDocument()
    expect(dialog.getByText(/無法改回待處理/)).toBeInTheDocument()
    const confirm = dialog.getByRole('button', { name: '確認標記' })
    const note = dialog.getByRole('textbox', { name: /處理說明/ })
    expect(confirm).toBeDisabled()
    fireEvent.change(note, { target: { value: '   ' } })
    expect(confirm).toBeDisabled()
    fireEvent.change(note, { target: { value: '處'.repeat(201) } })
    expect(confirm).toBeDisabled()
    fireEvent.change(note, { target: { value: ` ${'處'.repeat(200)} ` } })
    expect(confirm).toBeEnabled()
    fireEvent.click(dialog.getByRole('button', { name: '取消' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(paymentAnomaliesApi.resolve).not.toHaveBeenCalled()
  })

  it('送出去除前後空白的說明、提示成功並重新載入', async () => {
    paymentAnomaliesApi.resolve.mockResolvedValue({})
    const store = renderScreen()
    const dialog = within(await openResolveDialog())
    fireEvent.change(dialog.getByRole('textbox', { name: /處理說明/ }), { target: { value: '  已與買方確認，另行退款  ' } })
    fireEvent.click(dialog.getByRole('button', { name: '確認標記' }))
    await waitFor(() => expect(paymentAnomaliesApi.resolve).toHaveBeenCalledWith(ORDER_ANOMALY.id, '已與買方確認，另行退款'))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenCalledTimes(2))
    expect(messages(store)).toContain(`已將 ${ORDER_ANOMALY.merchantTradeNo} 標記為已處理`)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('已被他人處理（409）時顯示後端訊息並重新載入', async () => {
    paymentAnomaliesApi.resolve.mockRejectedValue(apiError(409, '付款異常已非待處理狀態'))
    const store = renderScreen()
    const dialog = within(await openResolveDialog())
    fireEvent.change(dialog.getByRole('textbox', { name: /處理說明/ }), { target: { value: '已確認' } })
    fireEvent.click(dialog.getByRole('button', { name: '確認標記' }))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenCalledTimes(2))
    expect(messages(store)).toContain('付款異常已非待處理狀態')
  })
})
