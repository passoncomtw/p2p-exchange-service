import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { merchantsApi } from 'src/apis/merchants'
import { CHAIN_WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import notificationReducer from 'console-web/slices/notificationSlice'
import { MerchantDrawer } from './MerchantDrawer'

vi.mock('src/apis/merchants', () => ({ merchantsApi: { detail: vi.fn(), resetPassword: vi.fn(), resetTotp: vi.fn() } }))

const LABELS = { reviewing: '待人工審核', processing: '處理中', completed: '已完成', rejected: '已駁回', failed: '失敗' }

const withdrawal = (id, status) => ({
  id, orderNo: `CW000${id}`, amount: '10', fee: '1', receiveAmount: '9', toAddress: 'T', status, rejectReason: null,
  txHash: null, confirmedAt: null, createdAt: `2026-12-09T0${id}:00:00Z`,
})

describe('商家詳情的下發紀錄狀態', () => {
  it('新狀態集合各有對應 tone', () => {
    expect(CHAIN_WITHDRAWAL_STATUS_TONE).toEqual({
      reviewing: 'warning', processing: 'info', completed: 'success', rejected: 'neutral', failed: 'danger',
    })
  })

  it('各狀態顯示中文標籤，不出現英文原值', async () => {
    merchantsApi.detail.mockResolvedValue({
      id: 3, name: '金穗兌換', status: 'active', loginEmail: 'a@b.c', createdAt: '2026-12-01T00:00:00Z',
      stats: { activeListings: 0, pausedListings: 0, lockedAmount: '0', matchedOrders: 0, paidOrders: 0 },
      recentDeposits: [],
      recentWithdrawals: Object.keys(LABELS).map((status, index) => withdrawal(index + 1, status)),
    })
    const store = configureStore({ reducer: { auth: () => ({ role: 'super' }), notification: notificationReducer } })
    render(<Provider store={store}><MerchantDrawer merchantId={3} onClose={() => {}} onChanged={() => {}} /></Provider>)

    for (const label of Object.values(LABELS)) expect(await screen.findByText(label)).toBeInTheDocument()
    expect(screen.getByText('下發 CW0001')).toBeInTheDocument()
    expect(screen.getByText('停權後該商家所有掛單自動下架，進行中訂單照常完成。')).toBeInTheDocument()
    for (const status of Object.keys(LABELS)) expect(screen.queryByText(status)).not.toBeInTheDocument()
  })
})

describe('商家詳情的帳號重設', () => {
  const DETAIL = {
    id: 3, name: '金穗兌換', status: 'active', loginEmail: 'owner@example.com', createdAt: '2026-12-01T00:00:00Z',
    stats: { activeListings: 0, pausedListings: 0, lockedAmount: '0', matchedOrders: 0, paidOrders: 0 },
    recentDeposits: [], recentWithdrawals: [],
  }
  const renderDrawer = (onChanged = vi.fn()) => {
    merchantsApi.detail.mockResolvedValue(DETAIL)
    const store = configureStore({ reducer: { auth: () => ({ role: 'super' }), notification: notificationReducer } })
    render(<Provider store={store}><MerchantDrawer merchantId={3} onClose={() => {}} onChanged={onChanged} /></Provider>)
    return store
  }
  afterEach(() => vi.clearAllMocks())

  it('重設密碼需確認，成功後顯示一次性臨時密碼並重新載入', async () => {
    merchantsApi.resetPassword.mockResolvedValue({ id: 3, loginEmail: 'owner@example.com', status: 'pending', temporaryPassword: 'Tmp-Pass-1234' })
    const onChanged = vi.fn()
    renderDrawer(onChanged)
    fireEvent.click(await screen.findByRole('button', { name: '重設密碼' }))
    const confirm = within(await screen.findByRole('dialog', { name: '重設密碼' }))
    expect(merchantsApi.resetPassword).not.toHaveBeenCalled()
    fireEvent.click(confirm.getByRole('button', { name: '重設密碼' }))
    expect(await screen.findByRole('dialog', { name: '臨時密碼' })).toHaveTextContent('Tmp-Pass-1234')
    expect(merchantsApi.resetPassword).toHaveBeenCalledWith(3)
    expect(onChanged).toHaveBeenCalled()
  })

  it('重設二次驗證需確認，成功後提示', async () => {
    merchantsApi.resetTotp.mockResolvedValue({})
    const store = renderDrawer()
    fireEvent.click(await screen.findByRole('button', { name: '重設二次驗證' }))
    const confirm = within(await screen.findByRole('dialog', { name: '重設二次驗證' }))
    fireEvent.click(confirm.getByRole('button', { name: '重設二次驗證' }))
    await waitFor(() => expect(merchantsApi.resetTotp).toHaveBeenCalledWith(3))
    await waitFor(() => expect(JSON.stringify(store.getState().notification)).toContain('已重設 金穗兌換 的二次驗證'))
  })
})
