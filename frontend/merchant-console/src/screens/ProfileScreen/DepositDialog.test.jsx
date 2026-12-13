import { render, screen } from '@testing-library/react'
import 'src/i18n'
import { walletApi } from 'src/apis/wallet'
import { DepositDialog } from './DepositDialog'

vi.mock('src/apis/wallet', () => ({
  walletApi: { depositInfo: vi.fn() },
}))

const ADDRESS = 'TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf'
const DEDICATED = { address: ADDRESS, memo: '', memoRequired: false, network: 'nile', currency: 'USDT' }
const MEMO_LABEL = 'Memo（轉帳時必須填寫）'

describe('商戶充值視窗', () => {
  afterEach(() => vi.resetAllMocks())

  it('顯示 TRC20 地址、QR Code 與提醒，不需要 Memo', async () => {
    walletApi.depositInfo.mockResolvedValue(DEDICATED)
    render(<DepositDialog onClose={vi.fn()} />)
    expect(await screen.findByText(ADDRESS)).toBeInTheDocument()
    expect(screen.getByText('只支援 TRC20 網路的 USDT，其他幣種或網路無法找回')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: '充值地址 QR Code' })).toBeInTheDocument()
    expect(screen.queryByText(MEMO_LABEL)).not.toBeInTheDocument()
  })

  it('共用收款地址時顯示 Memo 與提醒', async () => {
    walletApi.depositInfo.mockResolvedValue({ ...DEDICATED, memo: 'a1b2c3d4', memoRequired: true })
    render(<DepositDialog onClose={vi.fn()} />)
    expect(await screen.findByText('a1b2c3d4')).toBeInTheDocument()
    expect(screen.getByText('轉帳時務必填寫 Memo，否則無法自動入帳')).toBeInTheDocument()
  })

  it('取不到充值資訊時顯示錯誤，不顯示地址', async () => {
    walletApi.depositInfo.mockRejectedValue(new Error('503'))
    render(<DepositDialog onClose={vi.fn()} />)
    expect(await screen.findByText('無法取得充值資訊，充值功能可能尚未開放。')).toBeInTheDocument()
    expect(screen.queryByRole('img', { name: '充值地址 QR Code' })).not.toBeInTheDocument()
  })
})
