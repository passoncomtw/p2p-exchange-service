import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, within } from '@testing-library/react'
import 'src/i18n'
import { ledgersApi } from 'src/apis/ledgers'
import notificationReducer from 'console-web/slices/notificationSlice'
import LedgerScreen from '.'

vi.mock('src/apis/ledgers', () => ({ ledgersApi: { list: vi.fn() } }))

const ROW = {
  id: 1, userId: 12, ownerName: '0912345678', currency: 'USDT', type: 'fiat_dep_lock', amount: '100', balanceAfter: '100',
  balanceKind: 'locked', ref: 'P000000000000001', refKind: 'fiat_deposit', createdAt: '2026-12-09T03:00:00Z',
}
const rows = (count, offset = 0) => Array.from({ length: count }, (_, i) => ({ ...ROW, id: offset + i + 1, ref: `P${String(offset + i).padStart(15, '0')}` }))

const renderScreen = (role = 'finance') => {
  const store = configureStore({ reducer: { auth: () => ({ role }), notification: notificationReducer } })
  render(
    <Provider store={store}>
      <MemoryRouter><LedgerScreen /></MemoryRouter>
    </Provider>,
  )
}

describe('營運帳務流水', () => {
  beforeEach(() => ledgersApi.list.mockResolvedValue({ list: [ROW], total: 1 }))
  afterEach(() => vi.clearAllMocks())

  it('預設查全部、每頁 20 筆，不再顯示示意資料提示', async () => {
    renderScreen()
    await screen.findByText('0912345678')
    expect(screen.queryByText(/示意資料/)).not.toBeInTheDocument()
    expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: '', ref: '', limit: 20, offset: 0 })
  })

  it('顯示用戶、類型中文標籤、帶正負號與餘額種類的金額、變動後餘額與關聯單號種類', async () => {
    ledgersApi.list.mockResolvedValue({
      list: [
        ROW,
        { ...ROW, id: 2, type: 'fiat_dep_release', amount: '-100', balanceAfter: '0', ref: 'P000000000000001' },
        { ...ROW, id: 3, type: 'fiat_dep_credit', amount: '98.5', balanceAfter: '98.5', balanceKind: 'available' },
        { ...ROW, id: 4, type: 'deposit', amount: '1000', balanceAfter: '1000', balanceKind: 'available', ref: null, refKind: 'none' },
      ],
      total: 4,
    })
    renderScreen()
    await screen.findAllByText('0912345678')
    const [, lock, release, credit, deposit] = screen.getAllByRole('row')
    expect(within(lock).getByText('信用卡充值建立（鎖定增加）')).toBeInTheDocument()
    expect(within(lock).getByText('+100.00 鎖定')).toBeInTheDocument()
    expect(within(lock).getByText('P000000000000001（信用卡充值訂單）')).toBeInTheDocument()
    expect(within(release).getByText('信用卡充值移除鎖定（入帳或未完成）')).toBeInTheDocument()
    expect(within(release).getByText('−100.00 鎖定')).toBeInTheDocument()
    expect(within(release).getByText('0.00 鎖定')).toBeInTheDocument()
    expect(within(credit).getByText('信用卡充值入帳（可用增加）')).toBeInTheDocument()
    expect(within(credit).getByText('+98.50 可用')).toBeInTheDocument()
    expect(within(credit).getByText('98.50 可用')).toBeInTheDocument()
    expect(within(deposit).getByText('手動入金')).toBeInTheDocument()
    expect(within(deposit).getByText('—')).toBeInTheDocument()
  })

  it('選擇類型後以該類型重新查詢並回到第 1 頁', async () => {
    renderScreen()
    await screen.findByText('0912345678')
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '類型' }))
    fireEvent.click(await screen.findByRole('option', { name: /^信用卡充值入帳（可用增加）（\d+）$/ }))
    await screen.findByText('0912345678')
    expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: 'fiat_dep_credit', ref: '', limit: 20, offset: 0 })
  })

  it('單號搜尋送出後帶 ref 重新查詢，並去除前後空白', async () => {
    renderScreen()
    await screen.findByText('0912345678')
    fireEvent.change(screen.getByLabelText('關聯單號（前綴搜尋）'), { target: { value: '  P2P2026  ' } })
    fireEvent.click(screen.getByRole('button', { name: '搜尋' }))
    await screen.findByText('0912345678')
    expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: '', ref: 'P2P2026', limit: 20, offset: 0 })
  })

  it('分頁：總數超過 20 筆時可翻頁，offset 依頁數計算並顯示筆數摘要', async () => {
    ledgersApi.list.mockImplementation((params) => Promise.resolve({ list: rows(20, params?.offset ?? 0), total: 45 }))
    renderScreen()
    await screen.findByText('第 1–20 筆，共 45 筆・每頁 20 筆')
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await screen.findByText('第 21–40 筆，共 45 筆・每頁 20 筆')
    expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: '', ref: '', limit: 20, offset: 20 })
    fireEvent.click(screen.getByRole('button', { name: '下一頁' }))
    await screen.findByText('第 41–45 筆，共 45 筆・每頁 20 筆')
    expect(screen.getByRole('button', { name: '下一頁' })).toBeDisabled()
  })

  it('沒有符合的流水時顯示空狀態', async () => {
    ledgersApi.list.mockResolvedValue({ list: [], total: 0 })
    renderScreen()
    await screen.findByText('沒有符合條件的流水')
    expect(screen.getByText('第 0–0 筆，共 0 筆・每頁 20 筆')).toBeInTheDocument()
  })

  it('財務只可檢視，顯示僅檢視提示', async () => {
    renderScreen('finance')
    await screen.findByText('0912345678')
    expect(screen.getByText('此角色僅可檢視')).toBeInTheDocument()
  })

  it('類型選單顯示後端回的各類型筆數，沒有資料的類型顯示 0', async () => {
    ledgersApi.list.mockResolvedValue({ list: [ROW], total: 5, counts: { fiat_dep_lock: 3, transfer_out: 2 } })
    renderScreen()
    await screen.findByText('0912345678')
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '類型' }))
    const listbox = within(await screen.findByRole('listbox'))
    expect(listbox.getByRole('option', { name: /（3）$/ })).toBeInTheDocument()
    expect(listbox.getByRole('option', { name: /（2）$/ })).toBeInTheDocument()
    expect(listbox.getAllByRole('option', { name: /（0）$/ })).toHaveLength(12)
  })
})
