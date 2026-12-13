import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import 'src/i18n'
import { listingsApi } from 'src/apis/listings'
import { walletApi } from 'src/apis/wallet'
import notificationReducer from 'console-web/slices/notificationSlice'
import { CreateListingDrawer } from './CreateListingDrawer'

vi.mock('src/apis/listings', () => ({ listingsApi: { create: vi.fn() } }))
vi.mock('src/apis/wallet', () => ({ walletApi: { wallets: vi.fn() } }))

const renderDrawer = () => {
  const onDone = vi.fn()
  render(
    <Provider store={configureStore({ reducer: { notification: notificationReducer } })}>
      <CreateListingDrawer onClose={vi.fn()} onDone={onDone} />
    </Provider>,
  )
  return { onDone }
}

describe('建立掛單', () => {
  beforeEach(() => walletApi.wallets.mockResolvedValue([{ currency: 'USDT', availableBalance: '100' }]))
  afterEach(() => vi.clearAllMocks())

  it('買幣掛單不受可用餘額限制，送出 type=buy 建立掛單', async () => {
    listingsApi.create.mockResolvedValue({ id: 1 })
    const { onDone } = renderDrawer()

    fireEvent.click(screen.getByRole('button', { name: '買幣' }))
    fireEvent.change(screen.getByLabelText('收購總量（USDT）'), { target: { value: '200' } })
    const submit = screen.getByRole('button', { name: '建立掛單' })
    await waitFor(() => expect(submit).toBeEnabled())
    fireEvent.click(submit)

    await waitFor(() => expect(onDone).toHaveBeenCalled())
    expect(listingsApi.create).toHaveBeenCalledWith({
      type: 'buy',
      cryptoCurrency: 'USDT',
      fiatCurrency: 'TWD',
      totalAmount: '200',
      price: '32.45',
      minOrderFiat: '1000',
      maxOrderFiat: '100000',
    })
  })

  it('賣幣掛單超過可用餘額時不能送出', async () => {
    renderDrawer()

    fireEvent.change(await screen.findByLabelText(/出售總量/), { target: { value: '200' } })

    expect(await screen.findByRole('alert')).toHaveTextContent('出售總量超過可用餘額')
    expect(screen.getByRole('button', { name: '建立並鎖定額度' })).toBeDisabled()
  })
})
