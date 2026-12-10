import { useEffect } from 'react'
import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { render, screen } from '@testing-library/react'
import 'src/i18n'
import authReducer from 'src/slices/authSlice'
import notificationReducer from 'console-web/slices/notificationSlice'
import ProtectedRoute from 'src/components/ProtectedRoute'
import LoginScreen from 'src/screens/LoginScreen'

// 記錄每次路由變化，用來確認沒有在登入頁與受保護頁之間來回重導
const LocationRecorder = ({ visited }) => {
  const location = useLocation()
  useEffect(() => {
    visited.push(location.pathname)
  }, [location, visited])
  return null
}

const renderAt = (path, auth) => {
  const store = configureStore({
    reducer: { auth: authReducer, notification: notificationReducer },
    preloadedState: { auth: { username: null, error: null, role: 'super', mustChangePassword: false, ...auth } },
  })
  const visited = []
  render(
    <Provider store={store}>
      <MemoryRouter initialEntries={[path]}>
        <LocationRecorder visited={visited} />
        <Routes>
          <Route path="/login" element={<LoginScreen />} />
          <Route path="/" element={<ProtectedRoute><div>protected-home</div></ProtectedRoute>} />
        </Routes>
      </MemoryRouter>
    </Provider>,
  )
  return { visited }
}

const LOGIN_HEADING = '營運後台登入'

describe('ProtectedRoute 與 LoginScreen 登入狀態判斷', () => {
  it.each([
    ['/', { isAuth: true, token: null }, '/login'],
    ['/login', { isAuth: true, token: null }, '/login'],
    ['/', { isAuth: false, token: null }, '/login'],
    ['/login', { isAuth: false, token: null }, '/login'],
  ])('%s 在 %o 時停在登入頁且不迴圈', async (path, auth, expectedPath) => {
    const { visited } = renderAt(path, auth)

    expect(await screen.findByRole('heading', { name: LOGIN_HEADING })).toBeInTheDocument()
    expect(screen.queryByText('protected-home')).not.toBeInTheDocument()
    expect(visited.at(-1)).toBe(expectedPath)
    expect(visited.length).toBeLessThanOrEqual(2)
  })

  it.each([
    ['/', '/'],
    ['/login', '/'],
  ])('%s 在 isAuth=true 且有 token 時進入受保護頁', async (path, expectedPath) => {
    const { visited } = renderAt(path, { isAuth: true, token: 'x' })

    expect(await screen.findByText('protected-home')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: LOGIN_HEADING })).not.toBeInTheDocument()
    expect(visited.at(-1)).toBe(expectedPath)
    expect(visited.length).toBeLessThanOrEqual(2)
  })
})
