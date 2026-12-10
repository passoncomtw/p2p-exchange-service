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

describe('建立掛單', () => {
  it('買幣掛單只顯示示意提示，送出後不呼叫後端', async () => {
    walletApi.wallets.mockResolvedValue([{ currency: 'USDT', availableBalance: '100' }])
    const onClose = vi.fn()
    render(
      <Provider store={configureStore({ reducer: { notification: notificationReducer } })}>
        <CreateListingDrawer onClose={onClose} onDone={vi.fn()} />
      </Provider>,
    )

    fireEvent.click(screen.getByRole('button', { name: '買幣' }))
    expect(screen.getByRole('note')).toHaveTextContent('不會建立掛單')
    fireEvent.change(screen.getByLabelText('收購總量（USDT）'), { target: { value: '200' } })
    const submit = screen.getByRole('button', { name: '建立掛單' })
    await waitFor(() => expect(submit).toBeEnabled())
    fireEvent.click(submit)

    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(listingsApi.create).not.toHaveBeenCalled()
  })
})
