import { render, screen } from '@testing-library/react'
import 'src/i18n'
import { ordersApi } from 'src/apis/orders'
import { OrderDetail } from './OrderDetail'

vi.mock('src/apis/orders', () => ({
  ordersApi: { get: vi.fn(), logs: vi.fn() },
}))

const ORDER = {
  id: 9,
  orderNo: 'P2P0009',
  listingId: 1,
  buyerId: 2,
  status: 'matched',
  paymentChannel: 'manual',
  fiatAmount: '300',
  cryptoAmount: '10',
  createdAt: '2026-12-09T02:00:00Z',
}

const renderDetail = (detail) => {
  ordersApi.get.mockResolvedValue(detail)
  ordersApi.logs.mockResolvedValue({ list: [] })
  render(<OrderDetail order={ORDER} onRelease={vi.fn()} onClose={vi.fn()} />)
}

describe('商戶訂單詳情的收款帳戶', () => {
  afterEach(() => vi.resetAllMocks())

  it('買方自行轉帳的訂單顯示訂單成立時的收款帳戶', async () => {
    renderDetail({
      ...ORDER,
      receivingAccount: { bankName: '測試銀行', accountName: '測試商行', accountNumber: '000123456789' },
    })
    expect(await screen.findByText('000123456789')).toBeInTheDocument()
    expect(screen.getByText('收款銀行')).toBeInTheDocument()
    expect(screen.getByText('測試銀行')).toBeInTheDocument()
    expect(screen.getByText('測試商行')).toBeInTheDocument()
  })

  it('沒有收款帳戶時不顯示收款欄位', async () => {
    renderDetail({ ...ORDER, paymentChannel: 'ecpay', receivingAccount: null })
    await screen.findByText('P2P0009')
    expect(ordersApi.get).toHaveBeenCalledWith(9)
    expect(screen.queryByText('收款銀行')).not.toBeInTheDocument()
  })
})
