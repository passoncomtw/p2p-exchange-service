import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { MemoryRouter } from 'react-router'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import 'src/i18n'
import { settingsApi } from 'src/apis/settings'
import notificationReducer from 'console-web/slices/notificationSlice'
import SettingsScreen from '.'

vi.mock('src/apis/settings', () => ({ settingsApi: { get: vi.fn(), save: vi.fn() } }))

const SETTINGS = {
  paymentTimeLimitMinutes: 20,
  releaseTimeoutMinutes: 15,
  orderMinFiat: '500',
  orderMaxFiat: '50000',
  maxActiveOrders: 1,
  maxDailyCancellations: 3,
  withdrawFee: '1',
  withdrawNetworkFee: '0.5',
  withdrawAutoApproveThreshold: '100',
  cardDepositMinFiat: '300',
  cardDepositMaxFiat: '30000',
  rateSource: 'binance_fiat_price',
  rateAvailable: true,
  exchangeRates: [
    { source: 'binance_currency', lastSyncAt: '2026-12-10T01:00:00Z', lastSyncSuccess: true },
    { source: 'binance_fiat_price', lastSyncAt: '2026-12-10T02:00:00Z', lastSyncSuccess: true },
  ],
  updatedBy: null,
  updatedAt: '2026-12-09T00:00:00Z',
}

const renderScreen = () => {
  const store = configureStore({ reducer: { auth: () => ({ role: 'super' }), notification: notificationReducer } })
  render(<Provider store={store}><MemoryRouter><SettingsScreen /></MemoryRouter></Provider>)
}

describe('營運系統設定', () => {
  beforeEach(() => settingsApi.get.mockResolvedValue(SETTINGS))
  afterEach(() => vi.clearAllMocks())

  it('不提供付款時限、匯率來源選單與同步表，改為一行同步資訊', async () => {
    renderScreen()
    await screen.findByLabelText('放行逾時告警（分鐘）')
    expect(screen.queryByLabelText(/付款時限/)).not.toBeInTheDocument()
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(screen.getByText('匯率來源：幣安（每小時同步）')).toBeInTheDocument()
    expect(screen.getByText(/^最後同步：/)).toHaveTextContent(/12\/10 \d{2}:\d{2}$/)
    expect(screen.getByText('同步狀態：正常')).toBeInTheDocument()
  })

  it('欄位順序與名稱依設計稿，不附說明與最後更新時間', async () => {
    settingsApi.get.mockResolvedValue({ ...SETTINGS, updatedBy: 1 })
    renderScreen()
    await screen.findByLabelText('放行逾時告警（分鐘）')
    expect([...document.querySelectorAll('label')].map((label) => label.textContent)).toEqual([
      '放行逾時告警（分鐘）', '平台單筆最低（TWD）', '平台單筆最高（TWD）', '使用者同時進行中訂單上限', '每日取消達幾次暫停下單',
      '下發平台手續費（USDT）', '下發鏈上網路費（USDT）', '小額下發自動通過門檻（USDT）', '信用卡／匯款充值單筆下限（TWD）', '信用卡／匯款充值單筆上限（TWD）',
    ])
    expect(screen.queryByText(/只套用於之後建立的訂單|最後修改|鏈上網路費由平台負擔/)).not.toBeInTheDocument()
  })

  it('匯率超過 180 分鐘未同步時顯示暫停', async () => {
    settingsApi.get.mockResolvedValue({ ...SETTINGS, rateAvailable: false })
    renderScreen()
    expect(await screen.findByText('同步狀態：超過 180 分鐘沒有成功同步，匯率暫停使用')).toBeInTheDocument()
  })

  it('儲存仍呼叫 settings.save，隱藏的付款時限與匯率來源以讀回的值送出', async () => {
    settingsApi.save.mockResolvedValue({ ...SETTINGS, releaseTimeoutMinutes: 30, updatedAt: '2026-12-10T03:00:00Z' })
    renderScreen()
    fireEvent.change(await screen.findByLabelText('放行逾時告警（分鐘）'), { target: { value: '30' } })
    fireEvent.click(screen.getByRole('button', { name: '儲存設定' }))
    await waitFor(() => expect(settingsApi.save).toHaveBeenCalledWith({
      paymentTimeLimitMinutes: 20,
      releaseTimeoutMinutes: 30,
      orderMinFiat: '500',
      orderMaxFiat: '50000',
      maxActiveOrders: 1,
      maxDailyCancellations: 3,
      withdrawFee: '1',
      withdrawNetworkFee: '0.5',
      withdrawAutoApproveThreshold: '100',
      cardDepositMinFiat: '300',
      cardDepositMaxFiat: '30000',
      rateSource: 'binance_fiat_price',
    }))
  })

  it('欄位不合法時不能儲存', async () => {
    renderScreen()
    fireEvent.change(await screen.findByLabelText('放行逾時告警（分鐘）'), { target: { value: '99' } })
    expect(await screen.findByText('請輸入 5 至 60 之間的值')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '儲存設定' })).toBeDisabled()
  })
})
