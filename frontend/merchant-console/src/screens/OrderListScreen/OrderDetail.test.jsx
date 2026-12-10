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
    expect(ordersApi.get).toHaveBeenCalledWith(9, undefined)
    expect(screen.queryByText('收款銀行')).not.toBeInTheDocument()
  })
})

describe('商戶訂單詳情即時更新', () => {
  afterEach(() => vi.resetAllMocks())

  it('訂單版本改變時背景重讀詳情與紀錄', async () => {
    ordersApi.get.mockResolvedValue(ORDER)
    ordersApi.logs.mockResolvedValue({ list: [] })
    const detail = (version) => <OrderDetail order={ORDER} version={version} onRelease={vi.fn()} onClose={vi.fn()} />
    const { rerender } = render(detail(0))
    await screen.findByText('等待買家付款。逾時未付款時，系統自動取消並把數量退回掛單。', { exact: false })

    ordersApi.get.mockResolvedValue({ ...ORDER, status: 'paid', paidAmount: '300' })
    rerender(detail(1))

    expect(await screen.findByRole('button', { name: '確認收款並放行' })).toBeInTheDocument()
    expect(ordersApi.get).toHaveBeenLastCalledWith(9, { silent: true })
    expect(ordersApi.logs).toHaveBeenLastCalledWith(9, { silent: true })
  })
})
