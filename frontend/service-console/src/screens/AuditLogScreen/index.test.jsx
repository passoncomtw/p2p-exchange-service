import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { auditLogsApi } from 'src/apis/auditLogs'
import notificationReducer from 'console-web/slices/notificationSlice'
import AuditLogScreen from '.'

vi.mock('src/apis/auditLogs', () => ({ auditLogsApi: { list: vi.fn() } }))

const ORDER_LOG = {
  id: 1, orderId: 12, fromStatus: 'matched', toStatus: 'cancelled', operatorType: 'admin', operatorId: 2, operatorName: '客服王小明',
  remark: '買方無法付款', createdAt: '2026-12-09T03:00:00Z',
}
const LOGIN_LOG = {
  id: 2, adminId: null, username: 'ad***', success: false, reason: 'bad_password', ip: '203.0.113.10', forwardedFor: '', userAgent: 'x',
  createdAt: '2026-12-09T03:00:00Z',
}
const MERCHANT_LOG = {
  id: 3, merchantId: 4, action: 'reset_totp', statusBefore: 'active', statusAfter: 'pending', operatorId: 1, operatorName: null,
  createdAt: '2026-12-09T03:00:00Z',
}

const LOGS = { order_status_logs: [ORDER_LOG], backend_login_logs: [LOGIN_LOG], merchant_operation_logs: [MERCHANT_LOG] }

const renderScreen = () => {
  auditLogsApi.list.mockImplementation(async ({ source }) => ({ source, list: LOGS[source] ?? [], total: (LOGS[source] ?? []).length }))
  const store = configureStore({ reducer: { auth: () => ({ role: 'super' }), notification: notificationReducer } })
  render(<Provider store={store}><MemoryRouter><AuditLogScreen /></MemoryRouter></Provider>)
}

const cellsOf = (text) => [...screen.getByText(text).closest('tr').cells].map((cell) => cell.textContent)

describe('營運稽核紀錄', () => {
  afterEach(() => vi.clearAllMocks())

  it('預設查詢訂單狀態紀錄，轉為對象、動作、說明、操作人', async () => {
    renderScreen()
    await screen.findByText('訂單 #12')
    expect(auditLogsApi.list).toHaveBeenCalledWith({ source: 'order_status_logs', limit: 20, offset: 0 })
    expect(cellsOf('訂單 #12').slice(1)).toEqual(['訂單 #12', '待放行 → 已取消', '買方無法付款', '客服王小明'])
  })

  it('切換來源後依各自欄位顯示，缺少操作人名稱時顯示 ID', async () => {
    renderScreen()
    await screen.findByText('訂單 #12')
    fireEvent.click(within(screen.getByRole('tablist', { name: '紀錄來源' })).getByRole('tab', { name: '後台登入' }))
    await waitFor(() => expect(auditLogsApi.list).toHaveBeenLastCalledWith({ source: 'backend_login_logs', limit: 20, offset: 0 }))
    expect(await screen.findByText('登入失敗：密碼錯誤')).toBeInTheDocument()
    expect(screen.queryByText('訂單 #12')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('tab', { name: '商家操作' }))
    await screen.findByText('商家 #4')
    expect(cellsOf('商家 #4').slice(1)).toEqual(['商家 #4', '重設二次驗證', 'active → pending', '#1'])
  })
})
