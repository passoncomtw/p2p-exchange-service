import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { kycApi } from 'src/apis/kyc'
import notificationReducer from 'console-web/slices/notificationSlice'
import KycScreen from '.'

vi.mock('src/apis/kyc', () => ({
  kycApi: { list: vi.fn(), detail: vi.fn(), photo: vi.fn(), approve: vi.fn(), reject: vi.fn() },
}))
vi.mock('src/hooks/useBackendWebSocket', () => ({ useBackendWebSocket: () => {} }))

const ITEM = {
  userId: 21, username: '0912345678', phone: '0912****78', status: 'pending', rejectReason: null,
  submittedAt: '2026-12-09T03:00:00Z', reviewedAt: '2026-12-09T04:00:00Z', reviewerUsername: 'cs001',
}
const DETAIL = {
  userId: 21, username: '0912345678', phone: '0912****78', name: '王小明', idNumber: 'A123456789', status: 'pending',
  rejectReason: null, submittedAt: '2026-12-09T03:00:00Z', reviews: [],
}

const renderScreen = (role = 'cs') => {
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(<Provider store={store}><MemoryRouter><KycScreen /></MemoryRouter></Provider>)
}

const openDetail = async () => {
  fireEvent.click(within((await screen.findByText('21')).closest('tr')).getByRole('button', { name: '查看' }))
  return within(await screen.findByRole('dialog'))
}

describe('營運實名審核', () => {
  beforeEach(() => {
    kycApi.list.mockResolvedValue({ list: [ITEM], total: 1 })
    kycApi.detail.mockResolvedValue(DETAIL)
    kycApi.photo.mockResolvedValue({ mime: 'image/png', base64: 'iVBORw0KGgo=' })
  })
  afterEach(() => vi.clearAllMocks())

  it('分頁只有審核中、已通過、已駁回並顯示筆數，抓取全部狀態後在前端篩選', async () => {
    kycApi.list.mockResolvedValue({ list: [ITEM, { ...ITEM, userId: 22, status: 'rejected', rejectReason: '照片模糊' }], total: 2 })
    renderScreen()
    await screen.findByText('21')
    expect(kycApi.list).toHaveBeenCalledWith({ status: '', limit: 100, offset: 0 })
    expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual(['審核中1', '已通過0', '已駁回1'])
    fireEvent.click(screen.getByRole('tab', { name: /^已駁回/ }))
    expect(screen.getByText('22')).toBeInTheDocument()
    expect(screen.queryByText('21')).not.toBeInTheDocument()
    expect(screen.queryByText('照片模糊')).not.toBeInTheDocument()
    expect(kycApi.list).toHaveBeenCalledTimes(1)
  })

  it('欄位依設計稿，不顯示審核人；姓名取列表的遮蔽姓名，缺少時顯示 —，且不為列表查詢詳情', async () => {
    kycApi.list.mockResolvedValue({ list: [{ ...ITEM, maskedName: '王*明' }, { ...ITEM, userId: 22, maskedName: '' }], total: 2 })
    renderScreen()
    await screen.findByText('21')
    expect(screen.getAllByRole('columnheader').map((cell) => cell.textContent))
      .toEqual(['UID', '手機號碼', '姓名', '送出時間', '狀態', '操作'])
    expect(screen.queryByText(/cs001/)).not.toBeInTheDocument()
    expect(screen.getByText('21').closest('tr').cells[2]).toHaveTextContent('王*明')
    expect(screen.getByText('22').closest('tr').cells[2]).toHaveTextContent('—')
    expect(screen.queryByRole('note')).not.toBeInTheDocument()
    expect(kycApi.detail).not.toHaveBeenCalled()
  })

  it('詳情顯示實名資料；按通過直接呼叫 kyc.approve', async () => {
    kycApi.approve.mockResolvedValue({})
    renderScreen()
    const drawer = await openDetail()
    expect(await drawer.findByText('王小明')).toBeInTheDocument()
    expect(drawer.getByText('A123456789')).toBeInTheDocument()
    expect(await drawer.findByRole('img', { name: '身分證正面' })).toBeInTheDocument()
    expect(drawer.getByText('Demo 版本只使用測試資料。')).toBeInTheDocument()
    expect(drawer.queryByText('審核紀錄')).not.toBeInTheDocument()
    fireEvent.click(drawer.getByRole('button', { name: '通過' }))
    expect(screen.queryByRole('dialog', { name: '確認通過實名' })).not.toBeInTheDocument()
    await waitFor(() => expect(kycApi.approve).toHaveBeenCalledWith(21))
  })

  it('駁回須填原因，送出時去除前後空白並呼叫 kyc.reject', async () => {
    kycApi.reject.mockResolvedValue({})
    renderScreen()
    const drawer = await openDetail()
    await drawer.findByText('王小明')
    fireEvent.click(drawer.getByRole('button', { name: '駁回' }))
    expect(await drawer.findByText('請填寫駁回原因')).toBeInTheDocument()
    expect(kycApi.reject).not.toHaveBeenCalled()
    fireEvent.change(drawer.getByLabelText(/駁回原因/), { target: { value: ' 照片模糊 ' } })
    fireEvent.click(drawer.getByRole('button', { name: '駁回' }))
    await waitFor(() => expect(kycApi.reject).toHaveBeenCalledWith(21, '照片模糊'))
  })

  it('沒有實名審核權限的角色（財務）看不到通過與駁回', async () => {
    renderScreen('finance')
    const drawer = await openDetail()
    await drawer.findByText('王小明')
    expect(drawer.queryByRole('button', { name: '通過' })).not.toBeInTheDocument()
    expect(drawer.queryByRole('button', { name: '駁回' })).not.toBeInTheDocument()
  })
})
