import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import 'src/i18n'
import { walletApi } from 'src/apis/wallet'
import notificationReducer from 'console-web/slices/notificationSlice'
import { toUnits } from 'src/utils/money'
import { WithdrawDialog } from './WithdrawDialog'

vi.mock('src/apis/wallet', () => ({
  walletApi: { withdrawInfo: vi.fn(), withdraw: vi.fn() },
}))

const ADDRESS = 'TLa2f6VPqDgRE67v1736s7bJ8Ray5wYjU7'
const INFO = { currency: 'USDT', network: 'TRC20', fee: '1', networkFee: '0.5', minAmount: '10' }

const renderDialog = (props = {}) => {
  const onDone = vi.fn()
  render(
    <Provider store={configureStore({ reducer: { notification: notificationReducer } })}>
      <WithdrawDialog available={toUnits('100')} onClose={vi.fn()} onDone={onDone} {...props} />
    </Provider>,
  )
  return { onDone }
}

const amountInput = () => screen.getByLabelText('數量（USDT）')
const submitButton = () => screen.getByRole('button', { name: '送出，待營運審核' })

const fill = async (amount, fee = '1.00') => {
  await screen.findByText(new RegExp(`扣平台費 ${fee}`))
  fireEvent.change(screen.getByLabelText('出金地址（TRC20）'), { target: { value: ADDRESS } })
  fireEvent.change(amountInput(), { target: { value: amount } })
  fireEvent.change(screen.getByLabelText('二次驗證碼'), { target: { value: '123456' } })
}

describe('商戶出金視窗', () => {
  beforeEach(() => walletApi.withdrawInfo.mockResolvedValue(INFO))
  afterEach(() => vi.resetAllMocks())

  it('顯示手續費與網路費，填寫完整後顯示預估到帳並可送出', async () => {
    renderDialog()
    await fill('20.5')
    expect(screen.getByText(/鏈上網路費 0\.50/)).toBeInTheDocument()
    expect(screen.getByText('19.00 USDT')).toBeInTheDocument()
    expect(submitButton()).toBeEnabled()
  })

  it('超過 6 位小數即時擋下，不能送出', async () => {
    renderDialog()
    await fill('10.0000001')
    expect(screen.getByRole('alert')).toHaveTextContent('數量最多 6 位小數')
    expect(submitButton()).toBeDisabled()
  })

  it('低於最低額或超過可用額度時不能送出', async () => {
    renderDialog()
    await fill('9.99')
    expect(screen.getByRole('alert')).toHaveTextContent('最低出金數量為 10.00 USDT')
    fireEvent.change(amountInput(), { target: { value: '100.000001' } })
    expect(screen.getByRole('alert')).toHaveTextContent('超過可用餘額')
    expect(submitButton()).toBeDisabled()
  })

  it('未輸入 6 位數驗證碼時不能送出', async () => {
    renderDialog()
    await fill('20')
    fireEvent.change(screen.getByLabelText('二次驗證碼'), { target: { value: '12345' } })
    expect(submitButton()).toBeDisabled()
  })

  it('送出時帶 expectedFee、expectedNetworkFee 與驗證碼', async () => {
    walletApi.withdraw.mockResolvedValue({ id: 1 })
    const { onDone } = renderDialog()
    await fill('20')
    fireEvent.click(submitButton())
    await waitFor(() => expect(onDone).toHaveBeenCalled())
    expect(walletApi.withdraw).toHaveBeenCalledWith({ toAddress: ADDRESS, amount: '20', expectedFee: '1', expectedNetworkFee: '0.5', totpCode: '123456' })
  })

  it('手續費已變更（409）時重新取費，不關閉視窗', async () => {
    walletApi.withdraw.mockRejectedValue({ response: { status: 409, data: { message: '手續費已變更' } } })
    const { onDone } = renderDialog()
    await fill('20')
    walletApi.withdrawInfo.mockResolvedValue({ ...INFO, fee: '2', networkFee: '1' })
    fireEvent.click(submitButton())

    expect(await screen.findByText(/扣平台費 2.00/)).toBeInTheDocument()
    expect(screen.getByText(/手續費或網路費已調整/)).toBeInTheDocument()
    expect(screen.getByLabelText('二次驗證碼')).toHaveValue('')
    expect(walletApi.withdrawInfo).toHaveBeenCalledTimes(2)
    expect(onDone).not.toHaveBeenCalled()
  })

  it('取不到手續費時不能送出', async () => {
    walletApi.withdrawInfo.mockRejectedValue(new Error('network'))
    renderDialog()
    expect(await screen.findByText('無法取得費用資訊，暫時不能出金。')).toBeInTheDocument()
    expect(submitButton()).toBeDisabled()
  })
})
