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
const COUNTS = {
  crypto_deposit: 1, fiat_dep_lock: 2, fiat_dep_credit: 3, fiat_dep_release: 4, transfer_out: 5, transfer_in: 6,
  freeze: 7, unfreeze: 8, crypto_withdraw: 9, fee_deduct: 10, deposit: 0, withdraw: 0, fiat_deposit: 0, fiat_withdraw: 0,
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

const categoryTabs = () => within(screen.getByRole('tablist', { name: '流水類型' }))

describe('營運帳務流水', () => {
  beforeEach(() => ledgersApi.list.mockResolvedValue({ list: [ROW], total: 55, counts: COUNTS }))
  afterEach(() => vi.clearAllMocks())

  it('預設查全部、每頁 20 筆，不提供單號搜尋', async () => {
    renderScreen()
    await screen.findByText('0912345678')
    expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: '', limit: 20, offset: 0 })
    expect(screen.queryByLabelText(/關聯單號/)).not.toBeInTheDocument()
  })

  it('分類分頁依設計稿，筆數為後端 counts 加總', async () => {
    renderScreen()
    await screen.findByText('0912345678')
    expect(categoryTabs().getAllByRole('tab').map((tab) => tab.textContent))
      .toEqual(['全部55', '充值10', '放行轉出5', '放行入帳6', '鎖定／解除15', '下發19'])
  })

  it('單一類型的分類直接以該類型查詢；多類型的分類顯示細項並預設第一個', async () => {
    renderScreen()
    await screen.findByText('0912345678')
    fireEvent.click(categoryTabs().getByRole('tab', { name: /放行轉出/ }))
    await screen.findByText('0912345678')
    expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: 'transfer_out', limit: 20, offset: 0 })
    expect(screen.queryByRole('tablist', { name: '流水細項' })).not.toBeInTheDocument()

    fireEvent.click(categoryTabs().getByRole('tab', { name: /充值/ }))
    await screen.findByText('0912345678')
    expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: 'crypto_deposit', limit: 20, offset: 0 })
    const detail = within(screen.getByRole('tablist', { name: '流水細項' }))
    fireEvent.click(detail.getByRole('tab', { name: /信用卡充值入帳/ }))
    await screen.findByText('0912345678')
    expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: 'fiat_dep_credit', limit: 20, offset: 0 })
  })

  it('可用變動與鎖定變動分欄；鎖定與解除同時反向變動鎖定餘額', async () => {
    ledgersApi.list.mockResolvedValue({
      list: [
        ROW,
        { ...ROW, id: 2, type: 'fiat_dep_credit', amount: '98.5', balanceAfter: '98.5', balanceKind: 'available' },
        { ...ROW, id: 3, type: 'freeze', amount: '-30', balanceAfter: '70', balanceKind: 'available', ref: 'L12', refKind: 'listing' },
        { ...ROW, id: 4, type: 'unfreeze', amount: '30', balanceAfter: '100', balanceKind: 'available', ref: null, refKind: 'none' },
      ],
      total: 4,
      counts: COUNTS,
    })
    renderScreen()
    await screen.findAllByText('0912345678')
    expect(screen.getAllByRole('columnheader').map((cell) => cell.textContent)).toEqual(['時間', '錢包', '類型', '可用變動', '鎖定變動', '關聯單號'])
    const [, lock, credit, freeze, unfreeze] = screen.getAllByRole('row').map((row) => [...row.cells].map((cell) => cell.textContent))
    expect(lock.slice(2)).toEqual(['信用卡充值建立（鎖定增加）', '—', '+100.00', 'P000000000000001（信用卡充值訂單）'])
    expect(credit.slice(3, 5)).toEqual(['+98.50', '—'])
    expect(freeze.slice(3)).toEqual(['−30.00', '+30.00', 'L12（掛單）'])
    expect(unfreeze.slice(3)).toEqual(['+30.00', '−30.00', '—'])
  })

  it('數字分頁：可直接跳頁，offset 依頁數計算並顯示筆數摘要', async () => {
    ledgersApi.list.mockImplementation((params) => Promise.resolve({ list: rows(20, params?.offset ?? 0), total: 45, counts: COUNTS }))
    renderScreen()
    await screen.findByText('第 1–20 筆，共 45 筆・每頁 20 筆')
    const pager = within(screen.getByRole('navigation', { name: '流水分頁' }))
    expect(pager.getByRole('button', { name: '第 1 頁' })).toHaveAttribute('aria-current', 'page')
    fireEvent.click(pager.getByRole('button', { name: '第 3 頁' }))
    await screen.findByText('第 41–45 筆，共 45 筆・每頁 20 筆')
    expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: '', limit: 20, offset: 40 })
    expect(pager.getByRole('button', { name: '下一頁' })).toBeDisabled()
    fireEvent.click(pager.getByRole('button', { name: '上一頁' }))
    await screen.findByText('第 21–40 筆，共 45 筆・每頁 20 筆')
  })

  it('沒有符合的流水時顯示空狀態', async () => {
    ledgersApi.list.mockResolvedValue({ list: [], total: 0, counts: {} })
    renderScreen()
    await screen.findByText('沒有符合條件的流水')
    expect(screen.getByText('第 0–0 筆，共 0 筆・每頁 20 筆')).toBeInTheDocument()
  })

  it('財務只可檢視，顯示僅檢視提示', async () => {
    renderScreen('finance')
    await screen.findByText('0912345678')
    expect(screen.queryByText('此角色僅可檢視')).not.toBeInTheDocument()
  })
})
