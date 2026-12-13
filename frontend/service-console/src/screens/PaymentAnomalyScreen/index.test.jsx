import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { paymentAnomaliesApi } from 'src/apis/paymentAnomalies'
import notificationReducer from 'console-web/slices/notificationSlice'
import PaymentAnomalyScreen from '.'

vi.mock('src/apis/paymentAnomalies', () => ({ paymentAnomaliesApi: { list: vi.fn(), resolve: vi.fn() } }))

const ORDER_ANOMALY = {
  id: 1, orderId: 12, merchantTradeNo: 'O3K9ZQ2M7X1B8C4D6E0F', gatewayTradeNo: '2612091000000001', type: 'late_payment', amount: 3000,
  status: 'pending', resolvedByName: null, resolvedAt: null, resolveNote: null, createdAt: '2026-12-09T03:00:00Z',
}
const DEPOSIT_ANOMALY = { ...ORDER_ANOMALY, id: 2, orderId: undefined, merchantTradeNo: 'D000000000000000002', type: 'amount_mismatch' }

const renderScreen = ({ rows = [ORDER_ANOMALY, DEPOSIT_ANOMALY], role = 'super' } = {}) => {
  paymentAnomaliesApi.list.mockResolvedValue({ list: rows, total: rows.length })
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(<Provider store={store}><MemoryRouter><PaymentAnomalyScreen /></MemoryRouter></Provider>)
  return store
}

const rowOf = (text) => within(screen.getByText(text).closest('tr'))

describe('營運付款異常', () => {
  afterEach(() => vi.clearAllMocks())

  it('預設查詢待處理，列出類型、來源與金額，可依狀態與類型篩選', async () => {
    renderScreen()
    await screen.findByText(ORDER_ANOMALY.merchantTradeNo)
    expect(paymentAnomaliesApi.list).toHaveBeenCalledWith({ status: 'pending', type: '', limit: 20, offset: 0 })
    expect(rowOf(ORDER_ANOMALY.merchantTradeNo).getByText('逾期或無效付款')).toBeInTheDocument()
    expect(rowOf(ORDER_ANOMALY.merchantTradeNo).getByText('訂單 #12')).toBeInTheDocument()
    expect(rowOf(ORDER_ANOMALY.merchantTradeNo).getByText('3,000')).toBeInTheDocument()
    expect(rowOf(DEPOSIT_ANOMALY.merchantTradeNo).getByText('充值')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('tab', { name: '已處理' }))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenLastCalledWith({ status: 'resolved', type: '', limit: 20, offset: 0 }))
    fireEvent.click(screen.getByRole('tab', { name: '金額不符' }))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenLastCalledWith({ status: 'resolved', type: 'amount_mismatch', limit: 20, offset: 0 }))
  })

  it('客服只能處理訂單的異常，充值的異常不顯示處理按鈕', async () => {
    renderScreen({ role: 'cs' })
    await screen.findByText(ORDER_ANOMALY.merchantTradeNo)
    expect(rowOf(ORDER_ANOMALY.merchantTradeNo).getByRole('button', { name: '標記已處理' })).toBeInTheDocument()
    expect(rowOf(DEPOSIT_ANOMALY.merchantTradeNo).queryByRole('button', { name: '標記已處理' })).not.toBeInTheDocument()
  })

  it('處理說明必填且上限 200 字，送出去除前後空白後重新載入', async () => {
    paymentAnomaliesApi.resolve.mockResolvedValue({})
    const store = renderScreen()
    await screen.findByText(ORDER_ANOMALY.merchantTradeNo)
    fireEvent.click(rowOf(ORDER_ANOMALY.merchantTradeNo).getByRole('button', { name: '標記已處理' }))
    const dialog = within(await screen.findByRole('dialog'))
    const confirm = dialog.getByRole('button', { name: '確認已處理' })
    expect(confirm).toBeDisabled()
    fireEvent.change(dialog.getByLabelText(/處理說明/), { target: { value: 'x'.repeat(201) } })
    expect(confirm).toBeDisabled()
    fireEvent.change(dialog.getByLabelText(/處理說明/), { target: { value: ' 已退款給買方 ' } })
    fireEvent.click(confirm)
    await waitFor(() => expect(paymentAnomaliesApi.resolve).toHaveBeenCalledWith(1, '已退款給買方'))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenCalledTimes(2))
    expect(JSON.stringify(store.getState().notification)).toContain('已將 O3K9ZQ2M7X1B8C4D6E0F 標記為已處理')
  })

  it('已處理的異常顯示處理人與說明，不顯示處理按鈕', async () => {
    renderScreen({ rows: [{ ...ORDER_ANOMALY, status: 'resolved', resolvedByName: '客服王小明', resolvedAt: '2026-12-09T04:00:00Z', resolveNote: '已退款' }] })
    const row = within((await screen.findByText(ORDER_ANOMALY.merchantTradeNo)).closest('tr'))
    expect(row.getByText(/客服王小明.*已退款/)).toBeInTheDocument()
    expect(row.queryByRole('button', { name: '標記已處理' })).not.toBeInTheDocument()
  })
})
