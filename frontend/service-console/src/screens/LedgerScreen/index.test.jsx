import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { ledgersApi } from 'src/apis/ledgers'
import notificationReducer from 'console-web/slices/notificationSlice'
import LedgerScreen from '.'

vi.mock('src/apis/ledgers', () => ({ ledgersApi: { list: vi.fn() } }))

const ROW = {
  id: 1, userId: 12, ownerName: '0912345678', currency: 'USDT', type: 'fiat_dep_lock', amount: '100', balanceAfter: '100',
  balanceKind: 'locked', ref: 'P000000000000001', refKind: 'fiat_deposit', createdAt: '2026-12-09T03:00:00Z',
}
const COUNTS_BY_REF = {
  '': {
    crypto_deposit: 1, fiat_dep_lock: 2, fiat_dep_credit: 3, fiat_dep_release: 4, transfer_out: 5, transfer_in: 6,
    freeze: 7, unfreeze: 8, crypto_withdraw: 9, fee_deduct: 10,
  },
  P2P: { freeze: 3, unfreeze: 2 },
  CW: { freeze: 1, unfreeze: 1 },
  L: { freeze: 3, unfreeze: 5 },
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
  const respond = ({ ref = '' }) => Promise.resolve({ list: [ROW], total: 55, counts: COUNTS_BY_REF[ref] })

  beforeEach(() => { ledgersApi.list.mockImplementation(respond) })
  afterEach(() => vi.clearAllMocks())

  it('預設查全部、每頁 20 筆，不提供單號搜尋', async () => {
    renderScreen()
    await screen.findByText('0912345678')
    expect(ledgersApi.list).toHaveBeenCalledWith({ type: '', limit: 20, offset: 0 })
    expect(screen.queryByLabelText(/關聯單號/)).not.toBeInTheDocument()
  })

  it('七個分類分頁依設計稿，鎖定／解除依關聯單號前綴計數', async () => {
    renderScreen()
    await waitFor(() => expect(categoryTabs().getAllByRole('tab').map((tab) => tab.textContent))
      .toEqual(['全部55', '充值10', '放行轉出5', '放行入帳6', '出售下單鎖定／解除5', '下發21', '掛單鎖定／解除8']))
    expect(screen.queryByRole('tablist', { name: '流水細項' })).not.toBeInTheDocument()
  })

  it('單一類型的分類由後端分頁', async () => {
    renderScreen()
    await screen.findByText('0912345678')
    fireEvent.click(categoryTabs().getByRole('tab', { name: /放行轉出/ }))
    await waitFor(() => expect(ledgersApi.list).toHaveBeenLastCalledWith({ type: 'transfer_out', limit: 20, offset: 0 }))
  })

  it('多類型的分類逐一抓取後依時間合併', async () => {
    const entry = (id, type, createdAt) => ({ ...ROW, id, type, createdAt, refKind: 'listing', ref: `L${id}`, balanceKind: 'available', amount: '-1' })
    ledgersApi.list.mockImplementation(({ type, ref = '', limit }) => {
      if (limit !== 100) return respond({ ref })
      const list = type === 'freeze' ? [entry(1, 'freeze', '2026-12-01T00:00:00Z')] : [entry(2, 'unfreeze', '2026-12-02T00:00:00Z')]
      return Promise.resolve({ list, total: 1, counts: COUNTS_BY_REF[ref] })
    })
    renderScreen()
    await screen.findByText('0912345678')
    fireEvent.click(categoryTabs().getByRole('tab', { name: /掛單鎖定／解除/ }))
    await screen.findByText('第 1–2 筆，共 2 筆・每頁 20 筆')
    expect(ledgersApi.list).toHaveBeenCalledWith({ type: 'freeze', ref: 'L', limit: 100, offset: 0 })
    expect(ledgersApi.list).toHaveBeenCalledWith({ type: 'unfreeze', ref: 'L', limit: 100, offset: 0 })
    expect(screen.getAllByRole('row').slice(1).map((row) => row.cells[6].textContent)).toEqual(['L2', 'L1'])
  })

  it('欄位依設計稿：類型依關聯單號區分，掛單類型僅在可判定時顯示', async () => {
    ledgersApi.list.mockResolvedValue({
      list: [
        ROW,
        { ...ROW, id: 2, type: 'fiat_dep_credit', amount: '98.5', balanceAfter: '98.5', balanceKind: 'available' },
        { ...ROW, id: 3, type: 'freeze', amount: '-30', balanceAfter: '70', balanceKind: 'available', ref: 'L12', refKind: 'listing' },
        { ...ROW, id: 4, type: 'unfreeze', amount: '30', balanceAfter: '100', balanceKind: 'available', ref: null, refKind: 'none' },
        { ...ROW, id: 5, type: 'freeze', amount: '-5', balanceAfter: '95', balanceKind: 'available', ref: 'P2P1', refKind: 'order' },
        { ...ROW, id: 6, type: 'unfreeze', amount: '5', balanceAfter: '100', balanceKind: 'available', ref: 'P2P2', refKind: 'order' },
      ],
      total: 6,
      counts: {},
    })
    renderScreen()
    await screen.findAllByText('0912345678')
    expect(screen.getAllByRole('columnheader').map((cell) => cell.textContent))
      .toEqual(['時間', '錢包', '類型', '掛單類型', '可用變動', '鎖定變動', '關聯單號'])
    const cells = screen.getAllByRole('row').slice(1).map((row) => [...row.cells].slice(2).map((cell) => cell.textContent))
    expect(cells).toEqual([
      ['充值建立鎖定', '—', '—', '+100.00', 'P000000000000001'],
      ['充值入帳', '—', '+98.50', '—', 'P000000000000001'],
      ['建立掛單鎖定', '賣幣', '−30.00', '+30.00', 'L12'],
      ['解除鎖定', '—', '+30.00', '−30.00', '—'],
      ['出售下單鎖定', '買幣', '−5.00', '+5.00', 'P2P1'],
      ['訂單取消解除鎖定', '—', '+5.00', '−5.00', 'P2P2'],
    ])
  })

  it('數字分頁：可直接跳頁，offset 依頁數計算並顯示筆數摘要', async () => {
    ledgersApi.list.mockImplementation((params) => Promise.resolve({ list: rows(20, params?.offset ?? 0), total: 45, counts: COUNTS_BY_REF[''] }))
    renderScreen()
    await screen.findByText('第 1–20 筆，共 45 筆・每頁 20 筆')
    const pager = within(screen.getByRole('navigation', { name: '流水分頁' }))
    expect(pager.getByRole('button', { name: '第 1 頁' })).toHaveAttribute('aria-current', 'page')
    fireEvent.click(pager.getByRole('button', { name: '第 3 頁' }))
    await screen.findByText('第 41–45 筆，共 45 筆・每頁 20 筆')
    expect(ledgersApi.list).toHaveBeenCalledWith({ type: '', limit: 20, offset: 40 })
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

  it('財務只可檢視，不顯示提示文字', async () => {
    renderScreen('finance')
    await screen.findByText('0912345678')
    expect(screen.queryByText('此角色僅可檢視')).not.toBeInTheDocument()
  })
})
