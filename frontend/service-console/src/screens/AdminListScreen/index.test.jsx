import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { adminsApi } from 'src/apis/admins'
import notificationReducer from 'console-web/slices/notificationSlice'
import AdminListScreen from '.'

vi.mock('src/apis/admins', () => ({ adminsApi: { list: vi.fn(), create: vi.fn(), update: vi.fn(), resetPassword: vi.fn() } }))

const TEMPORARY_PASSWORD = 'Tq8wZr3mVx6pLs2n'
const SELF = { id: 1, username: 'admin001', name: '主管', role: 'super', status: 'active', mustChangePassword: false, lastLoginAt: '2026-12-10T01:00:00Z' }
const CS = { id: 2, username: 'cs001', name: '客服小美', role: 'cs', status: 'active', mustChangePassword: true, lastLoginAt: null }
const FINANCE = { id: 3, username: 'fin001', name: '財務阿明', role: 'finance', status: 'disabled', mustChangePassword: false, lastLoginAt: null }

const renderScreen = () => {
  const store = configureStore({ reducer: { auth: () => ({ role: 'super', adminId: SELF.id }), notification: notificationReducer } })
  render(<Provider store={store}><MemoryRouter><AdminListScreen /></MemoryRouter></Provider>)
}

const rowOf = (username) => within(screen.getByText(username).closest('tr'))

describe('營運管理員帳號', () => {
  beforeEach(() => adminsApi.list.mockResolvedValue([SELF, CS, FINANCE]))
  afterEach(() => vi.clearAllMocks())

  it('角色以標籤顯示，列表不提供變更角色；二次驗證沒有資料顯示 —，不標示待改密碼', async () => {
    renderScreen()
    await screen.findByText('cs001')
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument()
    expect(rowOf('cs001').getByText('客服')).toBeInTheDocument()
    expect(screen.getAllByRole('columnheader').slice(0, 7).map((cell) => cell.textContent))
      .toEqual(['帳號', '姓名', '角色', '二次驗證', '最後登入', '狀態', '操作'])
    expect(screen.getByText('cs001').closest('tr').cells[3]).toHaveTextContent('—')
    expect(screen.queryByText('待改密碼')).not.toBeInTheDocument()
  })

  it('自己的帳號不提供操作', async () => {
    renderScreen()
    await screen.findByText('admin001')
    expect(rowOf('admin001').queryByRole('button')).not.toBeInTheDocument()
  })

  it('停用與啟用只送出 status，呼叫 admins.update', async () => {
    adminsApi.update.mockResolvedValue({})
    renderScreen()
    await screen.findByText('cs001')
    fireEvent.click(rowOf('cs001').getByRole('button', { name: '停用' }))
    fireEvent.click(within(await screen.findByRole('dialog', { name: '停用帳號' })).getByRole('button', { name: '停用' }))
    await waitFor(() => expect(adminsApi.update).toHaveBeenCalledWith(CS.id, { status: 'disabled' }))

    fireEvent.click(rowOf('fin001').getByRole('button', { name: '啟用' }))
    fireEvent.click(within(await screen.findByRole('dialog', { name: '啟用帳號' })).getByRole('button', { name: '啟用' }))
    await waitFor(() => expect(adminsApi.update).toHaveBeenCalledWith(FINANCE.id, { status: 'active' }))
  })

  it('重設密碼呼叫 admins.resetPassword 並顯示一次性臨時密碼', async () => {
    adminsApi.resetPassword.mockResolvedValue({ id: CS.id, username: 'cs001', temporaryPassword: TEMPORARY_PASSWORD })
    renderScreen()
    await screen.findByText('cs001')
    fireEvent.click(rowOf('cs001').getByRole('button', { name: '重設密碼' }))
    fireEvent.click(within(await screen.findByRole('dialog', { name: '重設密碼' })).getByRole('button', { name: '重設密碼' }))
    expect(await screen.findByText(TEMPORARY_PASSWORD)).toBeInTheDocument()
    expect(adminsApi.resetPassword).toHaveBeenCalledWith(CS.id)
    fireEvent.click(screen.getByRole('button', { name: '我已記下' }))
    await waitFor(() => expect(screen.queryByText(TEMPORARY_PASSWORD)).not.toBeInTheDocument())
    expect(rowOf('cs001').getByRole('button', { name: '已寄送重設信' })).toBeInTheDocument()
  })

  it('新增管理員呼叫 admins.create 並顯示一次性臨時密碼', async () => {
    adminsApi.create.mockResolvedValue({ id: 9, username: 'cs002', temporaryPassword: TEMPORARY_PASSWORD })
    renderScreen()
    await screen.findByText('cs001')
    fireEvent.click(screen.getByRole('button', { name: '新增管理員' }))
    const dialog = within(await screen.findByRole('dialog', { name: '新增管理員' }))
    fireEvent.change(dialog.getByLabelText('帳號（Email）'), { target: { value: ' cs002@example.com ' } })
    fireEvent.change(dialog.getByLabelText('姓名'), { target: { value: '客服小華' } })
    fireEvent.click(dialog.getByRole('button', { name: '新增並寄送' }))
    await waitFor(() => expect(adminsApi.create).toHaveBeenCalledWith({ username: 'cs002@example.com', name: '客服小華', role: 'cs' }))
    expect(await screen.findByText(TEMPORARY_PASSWORD)).toBeInTheDocument()
  })

  it('帳號不是 Email 時不送出', async () => {
    renderScreen()
    await screen.findByText('cs001')
    fireEvent.click(screen.getByRole('button', { name: '新增管理員' }))
    const dialog = within(await screen.findByRole('dialog', { name: '新增管理員' }))
    fireEvent.change(dialog.getByLabelText('帳號（Email）'), { target: { value: 'cs002' } })
    fireEvent.click(dialog.getByRole('button', { name: '新增並寄送' }))
    expect(dialog.getByRole('alert')).toHaveTextContent('請輸入有效的 Email')
    expect(adminsApi.create).not.toHaveBeenCalled()
  })

  it('角色權限表依設計稿列出十個頁面，不列稽核紀錄', async () => {
    renderScreen()
    await screen.findByText('cs001')
    const table = screen.getByText('角色權限').nextElementSibling
    const pages = within(table).getAllByRole('row').slice(1).map((row) => row.cells[0].textContent)
    expect(pages).toEqual([
      '總覽', '訂單管理（催辦、取消）', '掛單管理', '充值與下發列表（審核）', '商家管理、開通商家',
      '使用者管理', '實名審核', '帳務流水', '管理員帳號', '系統設定',
    ])
  })
})
