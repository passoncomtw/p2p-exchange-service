import { render, screen } from '@testing-library/react'
import 'src/i18n'
import { ordersApi } from 'src/apis/orders'
import { OrderDetail } from './OrderDetail'

vi.mock('src/apis/orders', () => ({
  ordersApi: { get: vi.fn() },
}))

const ORDER = {
  id: 9,
  orderNo: 'P2P0009',
  listingId: 1,
  listingType: 'sell',
  price: '30',
  buyerId: 2,
  status: 'matched',
  fiatAmount: '300',
  cryptoAmount: '10',
  createdAt: '2026-12-09T02:00:00Z',
}

describe('商戶訂單詳情即時更新', () => {
  afterEach(() => vi.resetAllMocks())

  it('訂單版本改變時背景重讀詳情', async () => {
    ordersApi.get.mockResolvedValue(ORDER)
    const detail = (version) => <OrderDetail order={ORDER} version={version} onRelease={vi.fn()} onClose={vi.fn()} />
    const { rerender } = render(detail(0))
    await screen.findByText(/自掛單保留 10\.00 USDT/)

    ordersApi.get.mockResolvedValue({ ...ORDER, releaseDeadline: '2026-12-09T02:15:00Z', releasableAmount: '10' })
    rerender(detail(1))

    expect(await screen.findByRole('button', { name: '放行' })).toBeInTheDocument()
    expect(ordersApi.get).toHaveBeenLastCalledWith(9, { silent: true })
  })
})
