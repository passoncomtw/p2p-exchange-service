import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { render, screen } from '@testing-library/react'
import 'src/i18n'
import { merchantsApi } from 'src/apis/merchants'
import { CHAIN_WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import notificationReducer from 'console-web/slices/notificationSlice'
import { MerchantDrawer } from './MerchantDrawer'

vi.mock('src/apis/merchants', () => ({ merchantsApi: { detail: vi.fn() } }))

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
