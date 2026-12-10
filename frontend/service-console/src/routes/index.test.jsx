import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { render, screen, within } from '@testing-library/react'
import 'src/i18n'
import authReducer from 'src/slices/authSlice'
import notificationReducer from 'console-web/slices/notificationSlice'
import AppRoutes from 'src/routes'

vi.mock('src/apis/me', () => ({
  meApi: {
    profile: vi.fn(async () => ({ id: 1, username: 'tester', name: 'T', role: 'super', mustChangePassword: false, recentLogins: [] })),
    changePassword: vi.fn(),
  },
}))

vi.mock('src/apis/dashboard', () => ({
  dashboardApi: { summary: vi.fn(async () => ({
      pendingKycCount: 3, overdueReleaseCount: 2, todayTradeAmount: '0', todayTradeCount: 0, activeOrderCount: 0, pendingAnomalyCount: 0, pendingWithdrawalCount: 0,
    })) },
}))

const renderAt = (path, auth) => {
  const store = configureStore({
    reducer: { auth: authReducer, notification: notificationReducer },
    preloadedState: {
      auth: { isAuth: true, token: 'x', username: 'tester', adminId: 1, name: 'T', role: 'super', mustChangePassword: false, error: null, ...auth },
    },
  })
  render(
    <Provider store={store}>
      <MemoryRouter initialEntries={[path]}>
        <AppRoutes />
      </MemoryRouter>
    </Provider>,
  )
}

const sidebarLabels = async () => {
  const nav = await screen.findByRole('navigation')
  return within(nav).getAllByRole('link').map((link) => link.firstChild.textContent)
}

const VIEW_ONLY = '此角色僅可檢視'
const NO_PERMISSION = '您的角色沒有此頁面的權限'

describe('依角色控管選單、路由與僅可檢視提示', () => {
  it.each([
    ['super', ['總覽', '訂單管理', '掛單管理', '充值與下發列表', '商家管理', '使用者管理', '實名審核', '帳務流水', '管理員帳號', '系統設定']],
    ['cs', ['總覽', '訂單管理', '使用者管理', '實名審核']],
    ['finance', ['總覽', '充值與下發列表', '帳務流水']],
  ])('%s 的側邊欄只列出可檢視的頁面', async (role, expected) => {
    renderAt('/', { role })
    expect(await sidebarLabels()).toEqual(expected)
  })

  it('側邊欄徽章顯示總覽 API 的待處理筆數，0 筆不顯示', async () => {
    renderAt('/', { role: 'super' })
    const nav = await screen.findByRole('navigation')
    expect(await within(nav).findByLabelText('2 筆待處理')).toBeInTheDocument()
    expect(within(nav).getByRole('link', { name: /訂單管理/ })).toHaveTextContent('2')
    expect(within(nav).getByRole('link', { name: /實名審核/ })).toHaveTextContent('3')
    expect(within(nav).getByRole('link', { name: /充值與下發列表/ }).textContent).toBe('充值與下發列表')
  })

  it.each([
    ['cs', '/admins'],
    ['cs', '/wallet'],
    ['cs', '/ledger'],
    ['finance', '/orders'],
    ['finance', '/members'],
    ['finance', '/settings'],
    ['finance', '/merchants/new'],
  ])('%s 直接輸入 %s 顯示無權限', async (role, path) => {
    renderAt(path, { role })
    expect(await screen.findByText(NO_PERMISSION)).toBeInTheDocument()
  })

  it.each(['/payment-anomalies', '/platform-wallet', '/audit-logs'])('已移除的 %s 導回總覽', async (path) => {
    renderAt(path, { role: 'super' })
    expect(await screen.findByRole('heading', { level: 1, name: '總覽' })).toBeInTheDocument()
  })

  it.each(['super', 'cs', 'finance'])('%s 可進入「我的」', async (role) => {
    renderAt('/me', { role })
    expect(await screen.findByRole('heading', { name: '修改密碼' })).toBeInTheDocument()
    expect(screen.queryByText(NO_PERMISSION)).not.toBeInTheDocument()
  })

  it.each(['cs', 'finance'])('%s 的總覽顯示僅可檢視', async (role) => {
    renderAt('/', { role })
    expect(await screen.findByText(VIEW_ONLY)).toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: '放行逾時訂單' })).toBeInTheDocument()
  })

  it('cs 的總覽不顯示前往充值審核的連結；finance 顯示', async () => {
    renderAt('/', { role: 'cs' })
    await screen.findByText(VIEW_ONLY)
    expect(screen.queryByRole('link', { name: '前往審核' })).not.toBeInTheDocument()
  })

  it('finance 的總覽顯示前往充值審核的連結', async () => {
    renderAt('/', { role: 'finance' })
    expect(await screen.findByRole('link', { name: '前往審核' })).toBeInTheDocument()
  })

  it.each(['super', 'cs'])('%s 的總覽異常區顯示放行逾時筆數並可前往放行逾時分頁', async (role) => {
    renderAt('/', { role })
    expect(await screen.findByText('放行逾時訂單 2 筆')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '查看放行逾時訂單' })).toHaveAttribute('href', '/orders?tab=overdue')
  })

  it('finance 沒有訂單權限，只顯示筆數不提供連結', async () => {
    renderAt('/', { role: 'finance' })
    expect(await screen.findByText('放行逾時訂單 2 筆')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: '查看放行逾時訂單' })).not.toBeInTheDocument()
  })

  it('super 的總覽不顯示僅可檢視', async () => {
    renderAt('/', { role: 'super' })
    await screen.findByRole('heading', { name: '放行逾時訂單' })
    expect(screen.queryByText(VIEW_ONLY)).not.toBeInTheDocument()
  })

  it('finance 的帳務流水顯示僅可檢視', async () => {
    renderAt('/ledger', { role: 'finance' })
    expect(await screen.findByText(VIEW_ONLY)).toBeInTheDocument()
  })

  it('須改密碼時任何頁面都導向改密碼頁', async () => {
    renderAt('/orders', { role: 'cs', mustChangePassword: true })
    expect(await screen.findByRole('button', { name: '更新密碼並進入後台' })).toBeInTheDocument()
    expect(screen.queryByRole('navigation')).not.toBeInTheDocument()
  })

  it('不須改密碼時進入改密碼頁會導回首頁', async () => {
    renderAt('/change-password', { role: 'super' })
    expect(await screen.findByRole('navigation')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '更新密碼並進入後台' })).not.toBeInTheDocument()
  })
})
