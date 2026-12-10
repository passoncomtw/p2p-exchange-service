import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter, Route, Routes } from 'react-router'
import { render, screen } from '@testing-library/react'
import 'src/i18n'
import authReducer from 'src/slices/authSlice'
import notificationReducer from 'console-web/slices/notificationSlice'
import MainLayout from 'src/layout/MainLayout'
import LoginScreen from 'src/screens/LoginScreen'

vi.mock('src/apis/orders', () => ({ ordersApi: { list: vi.fn(async () => ({ list: [], total: 0 })) } }))

const renderAt = (path, auth) => {
  const store = configureStore({
    reducer: { auth: authReducer, notification: notificationReducer },
    preloadedState: {
      auth: {
        isAuth: false, token: null, email: null, merchantId: null, name: null, status: null,
        mustChangePassword: false, totpBound: false, submitting: false, totpRequired: false, ...auth,
      },
    },
  })
  render(
    <Provider store={store}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/login" element={<LoginScreen />} />
          <Route path="/" element={<MainLayout />}>
            <Route index element={<div>home</div>} />
          </Route>
        </Routes>
      </MemoryRouter>
    </Provider>,
  )
}

describe('Demo 標示', () => {
  it('登入畫面不顯示 Demo 標籤', () => {
    renderAt('/login', {})
    expect(screen.queryByText('Demo')).not.toBeInTheDocument()
  })

  it('登入後的頁面標題旁顯示 Demo 標籤', () => {
    renderAt('/', { isAuth: true, token: 'x', email: 'a@example.com', name: '範例商行', status: 'active', totpBound: true })
    expect(screen.getByText('Demo')).toBeInTheDocument()
  })
})
