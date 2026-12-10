import { fireEvent, render, screen, within } from '@testing-library/react'
import 'src/i18n'
import { auditLogsApi } from 'src/apis/auditLogs'
import AuditLogScreen from '.'

vi.mock('src/apis/auditLogs', () => ({ auditLogsApi: { list: vi.fn() } }))

const ORDER_LOGS = [
  {
    id: 2, orderId: 12, fromStatus: 'matched', toStatus: 'cancelled', operatorType: 'admin', operatorId: 3,
    operatorName: '客服王小明', remark: '營運強制取消', createdAt: '2026-12-09T03:01:00Z',
  },
  {
    id: 1, orderId: 12, fromStatus: null, toStatus: 'matched', operatorType: 'buyer', operatorId: 3,
    operatorName: null, remark: '<img src=x onerror=alert(1)>', createdAt: '2026-12-09T03:00:00Z',
  },
]

const LOGIN_LOGS = [
  {
    id: 5, adminId: null, username: 'My***', success: false, reason: 'unknown_user', ip: '203.0.113.10',
    forwardedFor: '198.51.100.7', userAgent: 'Mozilla/5.0', createdAt: '2026-12-09T03:00:00Z',
  },
]

const respond = (source, list, total = list.length) => ({ source, list, total })

const rowOf = (text) => within(screen.getByText(text).closest('tr'))

describe('稽核紀錄', () => {
  beforeEach(() => {
    auditLogsApi.list.mockImplementation(async ({ source }) => (
      source === 'backend_login_logs' ? respond(source, LOGIN_LOGS) : respond(source, ORDER_LOGS)
    ))
  })
  afterEach(() => vi.clearAllMocks())

  it('預設查訂單狀態、每頁 20 筆', async () => {
    render(<AuditLogScreen />)
    await screen.findByText('營運強制取消')
    expect(auditLogsApi.list).toHaveBeenLastCalledWith({ source: 'order_status_logs', limit: 20, offset: 0 })
    expect(screen.getAllByRole('tab')).toHaveLength(7)
    expect(screen.getByRole('tab', { name: '訂單狀態' })).toHaveAttribute('aria-selected', 'true')
  })

  it('只有管理員顯示名稱；買方只顯示使用者 ID，備註以純文字顯示', async () => {
    const { container } = render(<AuditLogScreen />)
    await screen.findByText('營運強制取消')
    expect(rowOf('營運強制取消').getByText('管理員・客服王小明')).toBeInTheDocument()
    const buyerRow = rowOf('<img src=x onerror=alert(1)>')
    expect(buyerRow.getByText('買方・使用者 #3')).toBeInTheDocument()
    expect(buyerRow.queryByText(/客服王小明/)).not.toBeInTheDocument()
    expect(container.querySelector('img')).toBeNull()
  })

  it('切換到後台登入後以該來源重新查詢並回到第 1 頁，顯示未驗證標示與遮罩後的帳號', async () => {
    auditLogsApi.list.mockImplementation(async ({ source }) => (
      source === 'backend_login_logs' ? respond(source, LOGIN_LOGS) : respond(source, ORDER_LOGS, 45)
    ))
    render(<AuditLogScreen />)
    await screen.findByText('營運強制取消')
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await screen.findByText('共 45 筆・第 2 頁')
    expect(auditLogsApi.list).toHaveBeenLastCalledWith({ source: 'order_status_logs', limit: 20, offset: 20 })

    fireEvent.click(screen.getByRole('tab', { name: '後台登入' }))
    await screen.findByText('My***')
    expect(auditLogsApi.list).toHaveBeenLastCalledWith({ source: 'backend_login_logs', limit: 20, offset: 0 })
    expect(screen.getByRole('columnheader', { name: 'X-Forwarded-For（未驗證）' })).toBeInTheDocument()
    expect(screen.getByText(/X-Forwarded-For 由用戶端送出，未經驗證/)).toBeInTheDocument()
    const row = rowOf('My***')
    expect(row.getByText('失敗')).toBeInTheDocument()
    expect(row.getByText('帳號不存在')).toBeInTheDocument()
    expect(row.getByText('198.51.100.7')).toBeInTheDocument()
  })

  it('最後一頁時不能再下一頁', async () => {
    auditLogsApi.list.mockImplementation(async ({ source }) => respond(source, ORDER_LOGS, 20))
    render(<AuditLogScreen />)
    await screen.findByText('營運強制取消')
    expect(screen.getByRole('button', { name: '下一頁' })).toBeDisabled()
  })
})
