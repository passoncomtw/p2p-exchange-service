import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { walletApi } from 'src/apis/wallet'
import LedgerScreen from '.'

vi.mock('src/apis/wallet', () => ({ walletApi: { ledgers: vi.fn() } }))

const ENTRY = { type: 'deposit', amount: '100', balanceAfter: '100', refOrderNo: null, createdAt: '2026-12-09T03:00:00Z' }
const entries = (count, offset = 0) => Array.from({ length: count }, (_, i) => ({ ...ENTRY, refOrderNo: `P2P${String(offset + i).padStart(12, '0')}` }))

const showsSummary = (range) => waitFor(() =>
  expect(screen.getByRole('navigation', { name: '流水分頁' })).toHaveTextContent(`第 ${range} 筆，共 45 筆・每頁 20 筆`))

describe('商戶流水列表', () => {
  beforeEach(() => walletApi.ledgers.mockResolvedValue({ list: [ENTRY], total: 1 }))
  afterEach(() => vi.clearAllMocks())

  it('預設查全部、每頁 20 筆，由伺服端篩選', async () => {
    render(<LedgerScreen />)
    await screen.findByText('充值入帳')
    expect(walletApi.ledgers).toHaveBeenLastCalledWith({ category: '', ref: '', limit: 20, offset: 0 })
  })

  it('切換分類後以該分類向伺服端查詢', async () => {
    render(<LedgerScreen />)
    await screen.findByText('充值入帳')
    fireEvent.click(screen.getByRole('tab', { name: /放行轉出/ }))
    await screen.findByText('充值入帳')
    expect(walletApi.ledgers).toHaveBeenLastCalledWith({ category: 'release', ref: '', limit: 20, offset: 0 })
  })

  it('單號搜尋帶 ref 查詢並回到第 1 頁', async () => {
    render(<LedgerScreen />)
    await screen.findByText('充值入帳')
    fireEvent.change(screen.getByLabelText('搜尋關聯單號'), { target: { value: 'P2P2026' } })
    await screen.findByText('充值入帳')
    expect(walletApi.ledgers).toHaveBeenLastCalledWith({ category: '', ref: 'P2P2026', limit: 20, offset: 0 })
  })

  it('分頁：offset 依頁數計算，顯示筆數摘要', async () => {
    walletApi.ledgers.mockImplementation((params) => Promise.resolve({ list: entries((params?.offset ?? 0) >= 40 ? 5 : 20, params?.offset ?? 0), total: 45 }))
    render(<LedgerScreen />)
    await showsSummary('1–20')
    fireEvent.click(screen.getByRole('button', { name: '第 3 頁' }))
    await showsSummary('41–45')
    expect(walletApi.ledgers).toHaveBeenLastCalledWith({ category: '', ref: '', limit: 20, offset: 40 })
  })

  it('信用卡充值三種流水顯示中文標籤，鎖定與可用欄位分開', async () => {
    walletApi.ledgers.mockResolvedValue({
      list: [
        { ...ENTRY, type: 'fiat_dep_lock', amount: '30', refOrderNo: 'P000000000000001' },
        { ...ENTRY, type: 'fiat_dep_credit', amount: '29', refOrderNo: 'P000000000000001' },
        { ...ENTRY, type: 'fiat_dep_release', amount: '-30', refOrderNo: 'P000000000000001' },
      ],
      total: 3,
    })
    render(<LedgerScreen />)
    await screen.findByText('信用卡充值建立（鎖定增加）')
    const rows = screen.getAllByRole('row')
    expect(within(rows[1]).getByText(/^\+30/)).toBeInTheDocument()
    expect(within(rows[2]).getByText('信用卡充值入帳（可用增加）')).toBeInTheDocument()
    expect(within(rows[3]).getByText('信用卡充值移除鎖定')).toBeInTheDocument()
  })

  it('分頁籤帶筆數，放行入帳查詢後端 receive 分類', async () => {
    walletApi.ledgers.mockImplementation((params) => Promise.resolve({ list: [ENTRY], total: params?.category === 'receive' ? 2 : 1 }))
    render(<LedgerScreen />)
    expect(await screen.findByRole('tab', { name: /全部\s*1/ })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: /放行入帳\s*2/ })).toBeInTheDocument()
  })

  it('鏈上網路費顯示為鎖定扣除', async () => {
    walletApi.ledgers.mockResolvedValue({ list: [{ ...ENTRY, type: 'network_fee_deduct', amount: '-0.5', refOrderNo: 'CW20261013-007' }], total: 1 })
    render(<LedgerScreen />)
    expect(await screen.findByText('鏈上網路費')).toBeInTheDocument()
  })

  it('出金的鎖定顯示為出金申請', async () => {
    walletApi.ledgers.mockResolvedValue({ list: [{ ...ENTRY, type: 'freeze', amount: '-5', refOrderNo: 'CW20261013-007' }], total: 1 })
    render(<LedgerScreen />)
    expect(await screen.findByText('出金申請（審核中）')).toBeInTheDocument()
  })

  it('沒有符合的流水時顯示空狀態', async () => {
    walletApi.ledgers.mockResolvedValue({ list: [], total: 0 })
    render(<LedgerScreen />)
    await screen.findByText('沒有符合條件的流水')
  })
})
