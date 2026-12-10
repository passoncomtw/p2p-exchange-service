import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { walletApi } from 'src/apis/wallet'
import notificationReducer from 'console-web/slices/notificationSlice'
import { toUnits } from 'src/utils/money'
import { WithdrawDialog } from './WithdrawDialog'

vi.mock('src/apis/wallet', () => ({
  walletApi: { withdrawInfo: vi.fn(), withdraw: vi.fn() },
}))

const ADDRESS = 'TLa2f6VPqDgRE67v1736s7bJ8Ray5wYjU7'
const INFO = { currency: 'USDT', network: 'TRC20', fee: '1', minAmount: '10' }

const renderDialog = (props = {}) => {
  const onDone = vi.fn()
  render(
    <Provider store={configureStore({ reducer: { notification: notificationReducer } })}>
      <WithdrawDialog available={toUnits('100')} onClose={vi.fn()} onDone={onDone} {...props} />
    </Provider>,
  )
  return { onDone }
}

const fill = async (amount) => {
  await screen.findByText('1.00 USDT')
  fireEvent.change(screen.getByLabelText('提幣地址（TRC20）'), { target: { value: ADDRESS } })
  fireEvent.change(screen.getByLabelText('數量（USDT，含手續費）'), { target: { value: amount } })
}

// 確認視窗開啟時下層的提幣視窗為 aria-hidden，只剩確認視窗可被查詢
const openConfirm = async () => within(await screen.findByRole('dialog'))

describe('商戶提幣視窗', () => {
  beforeEach(() => walletApi.withdrawInfo.mockResolvedValue(INFO))
  afterEach(() => vi.resetAllMocks())

  it('顯示手續費、最低額與預估到帳', async () => {
    renderDialog()
    await fill('20.5')
    expect(screen.getByText('最低 10.00 USDT，最多 6 位小數')).toBeInTheDocument()
    expect(screen.getByText('19.5 USDT')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '送出提幣申請' })).toBeEnabled()
  })

  it('超過 6 位小數即時擋下，不能送出', async () => {
    renderDialog()
    await fill('10.0000001')
    expect(screen.getByRole('alert')).toHaveTextContent('數量最多 6 位小數')
    expect(screen.getByRole('button', { name: '送出提幣申請' })).toBeDisabled()
  })

  it('低於最低額或超過可用額度時不能送出', async () => {
    renderDialog()
    await fill('9.99')
    expect(screen.getByRole('alert')).toHaveTextContent('最低提幣數量為 10.00 USDT')
    fireEvent.change(screen.getByLabelText('數量（USDT，含手續費）'), { target: { value: '100.000001' } })
    expect(screen.getByRole('alert')).toHaveTextContent('超過可用餘額')
    expect(screen.getByRole('button', { name: '送出提幣申請' })).toBeDisabled()
  })

  it('送出時帶 expectedFee 與驗證碼', async () => {
    walletApi.withdraw.mockResolvedValue({ id: 1 })
    const { onDone } = renderDialog()
    await fill('20')
    fireEvent.click(screen.getByRole('button', { name: '送出提幣申請' }))
    const confirm = await openConfirm()
    expect(confirm.getByText('19 USDT')).toBeInTheDocument()
    fireEvent.change(confirm.getByLabelText('二次驗證碼'), { target: { value: '123456' } })
    fireEvent.click(confirm.getByRole('button', { name: '確認提幣' }))
    await waitFor(() => expect(onDone).toHaveBeenCalled())
    expect(walletApi.withdraw).toHaveBeenCalledWith({ toAddress: ADDRESS, amount: '20', expectedFee: '1', totpCode: '123456' })
  })

  it('手續費已變更（409）時重新取費並回到輸入畫面，不關閉視窗', async () => {
    walletApi.withdraw.mockRejectedValue({ response: { status: 409, data: { message: '手續費已變更' } } })
    const { onDone } = renderDialog()
    await fill('20')
    fireEvent.click(screen.getByRole('button', { name: '送出提幣申請' }))
    const confirm = await openConfirm()
    fireEvent.change(confirm.getByLabelText('二次驗證碼'), { target: { value: '123456' } })
    walletApi.withdrawInfo.mockResolvedValue({ ...INFO, fee: '2' })
    fireEvent.click(confirm.getByRole('button', { name: '確認提幣' }))

    expect(await screen.findByText('2.00 USDT')).toBeInTheDocument()
    expect(screen.getByText(/手續費已調整/)).toBeInTheDocument()
    expect(screen.queryByLabelText('二次驗證碼')).not.toBeInTheDocument()
    expect(walletApi.withdrawInfo).toHaveBeenCalledTimes(2)
    expect(onDone).not.toHaveBeenCalled()
    expect(screen.getByText('18 USDT')).toBeInTheDocument()
  })

  it('取不到手續費時不能送出', async () => {
    walletApi.withdrawInfo.mockRejectedValue(new Error('network'))
    renderDialog()
    expect(await screen.findByText('無法取得手續費資訊，暫時不能提幣。')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '送出提幣申請' })).toBeDisabled()
  })
})
