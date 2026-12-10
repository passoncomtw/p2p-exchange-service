import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { paymentAnomaliesApi } from 'src/apis/paymentAnomalies'
import PaymentAnomalyScreen from '.'

vi.mock('src/apis/paymentAnomalies', () => ({ paymentAnomaliesApi: { list: vi.fn() } }))

const ORDER_ANOMALY = {
  id: 1, orderId: 12, merchantTradeNo: 'O3K9ZQ2M7X1B8C4D6E0F', gatewayTradeNo: '2612091000000001',
  type: 'late_payment', amount: 3000, createdAt: '2026-12-09T03:00:00Z',
}
const DEPOSIT_ANOMALY = { ...ORDER_ANOMALY, id: 2, orderId: undefined, merchantTradeNo: 'FD0001', type: 'callback_missing' }

const renderScreen = (total = 2) => {
  paymentAnomaliesApi.list.mockResolvedValue({ list: [ORDER_ANOMALY, DEPOSIT_ANOMALY], total })
  const store = configureStore({ reducer: { auth: () => ({ role: 'cs' }) } })
  render(<Provider store={store}><PaymentAnomalyScreen /></Provider>)
}

describe('付款異常列表', () => {
  afterEach(() => vi.clearAllMocks())

  it('顯示異常類型與來源；沒有訂單編號的是信用卡充值', async () => {
    renderScreen()
    const orderRow = within((await screen.findByText(ORDER_ANOMALY.merchantTradeNo)).closest('tr'))
    expect(orderRow.getByText('逾期或非有效付款')).toBeInTheDocument()
    expect(orderRow.getByText('訂單 #12')).toBeInTheDocument()
    expect(orderRow.getByText('3,000')).toBeInTheDocument()
    const depositRow = within(screen.getByText('FD0001').closest('tr'))
    expect(depositRow.getByText('未收到付款通知')).toBeInTheDocument()
    expect(depositRow.getByText('信用卡充值')).toBeInTheDocument()
  })

  it('換頁帶 offset', async () => {
    renderScreen(45)
    await screen.findByText('FD0001')
    expect(paymentAnomaliesApi.list).toHaveBeenLastCalledWith({ limit: 20, offset: 0 })
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await waitFor(() => expect(paymentAnomaliesApi.list).toHaveBeenLastCalledWith({ limit: 20, offset: 20 }))
  })
})
