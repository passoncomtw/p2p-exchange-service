import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter, Route, Routes } from 'react-router'
import { fireEvent, render, screen, within } from '@testing-library/react'
import 'src/i18n'
import authReducer from 'src/slices/authSlice'
import notificationReducer from 'console-web/slices/notificationSlice'
import MainLayout from 'src/layout/MainLayout'
import LoginScreen from 'src/screens/LoginScreen'

vi.mock('src/apis/dashboard', () => ({
  dashboardApi: { summary: vi.fn(async () => ({ overdueReleaseCount: 0, pendingWithdrawalCount: 0, pendingKycCount: 0 })) },
}))

const renderAt = (path, auth) => {
  const store = configureStore({
    reducer: { auth: authReducer, notification: notificationReducer },
    preloadedState: {
      auth: { isAuth: false, token: null, username: null, adminId: null, name: null, role: null, mustChangePassword: false, error: null, ...auth },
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
    renderAt('/', { isAuth: true, token: 'x', username: 'tester', role: 'super' })
    expect(screen.getByText('Demo')).toBeInTheDocument()
  })
})

describe('帳號選單', () => {
  it('只有我的與登出，不提供語言切換', () => {
    renderAt('/', { isAuth: true, token: 'x', username: 'tester', role: 'super' })
    fireEvent.click(screen.getByRole('button', { name: '開啟選單' }))
    const items = screen.getAllByRole('menuitem').map((item) => item.textContent)
    expect(items).toEqual(['我的', '登出'])
  })

  it('顯示姓名與「帳號 · 角色」', () => {
    renderAt('/', { isAuth: true, token: 'x', username: 'cs01', name: '林客服', role: 'cs' })
    fireEvent.click(screen.getByRole('button', { name: '開啟選單' }))
    const menu = screen.getByRole('menu')
    expect(within(menu).getByText('林客服')).toBeInTheDocument()
    expect(within(menu).getByText('cs01 · 客服')).toBeInTheDocument()
  })
})

describe('頁首角色標籤', () => {
  it.each([['super', '超級管理員'], ['cs', '客服'], ['finance', '財務']])('%s 顯示 %s', (role, label) => {
    renderAt('/', { isAuth: true, token: 'x', username: 'tester', role })
    expect(within(screen.getByRole('banner')).getByText(label)).toBeInTheDocument()
  })
})
