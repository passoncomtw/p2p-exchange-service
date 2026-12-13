import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter, Outlet, Route, Routes } from 'react-router'
import { render, screen } from '@testing-library/react'
import 'src/i18n'
import { listingsApi } from 'src/apis/listings'
import notificationReducer from 'console-web/slices/notificationSlice'
import ListingListScreen from '.'

vi.mock('src/apis/listings', () => ({ listingsApi: { list: vi.fn() } }))

const LISTING = {
  id: 1,
  type: 'sell',
  status: 'active',
  price: '30',
  totalAmount: '500',
  remainingAmount: '400',
  minOrderFiat: '500',
  maxOrderFiat: '10000',
  createdAt: '2026-12-09T02:00:00Z',
}

describe('商戶掛單額度', () => {
  it('成交與保留取自訂單彙總，沒有訂單的掛單為 0', async () => {
    listingsApi.list.mockResolvedValue([LISTING, { ...LISTING, id: 2, remainingAmount: '500' }])
    const context = {
      summary: { data: { listings: [{ listingId: 1, soldAmount: '88.5', reservedAmount: '11.5' }] }, error: false },
      orderVersion: 0,
    }
    render(
      <Provider store={configureStore({ reducer: { notification: notificationReducer } })}>
        <MemoryRouter>
          <Routes>
            <Route element={<Outlet context={context} />}>
              <Route path="/" element={<ListingListScreen />} />
            </Route>
          </Routes>
        </MemoryRouter>
      </Provider>,
    )

    expect(await screen.findByText(/88\.50 \/ 11\.50 \/ 400\.00/)).toBeInTheDocument()
    expect(screen.getByText(/0\.00 \/ 0\.00 \/ 500\.00/)).toBeInTheDocument()
  })
})
