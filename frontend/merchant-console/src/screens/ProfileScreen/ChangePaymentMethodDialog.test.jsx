import { configureStore } from '@reduxjs/toolkit'
import { Provider } from 'react-redux'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import 'src/i18n'
import { paymentMethodsApi } from 'src/apis/paymentMethods'
import notificationReducer from 'console-web/slices/notificationSlice'
import { ChangePaymentMethodDialog } from './ChangePaymentMethodDialog'

vi.mock('src/apis/paymentMethods', () => ({
  paymentMethodsApi: { change: vi.fn() },
}))

const CURRENT = { id: 7, bankName: '測試銀行', accountName: '測試商行', accountNumber: '000123456789' }
const NEXT = '下一步'
const CONFIRM = '確認更換'

const renderDialog = () => {
  const onDone = vi.fn()
  const store = configureStore({ reducer: { notification: notificationReducer } })
  render(
    <Provider store={store}>
      <ChangePaymentMethodDialog current={CURRENT} onClose={vi.fn()} onDone={onDone} />
    </Provider>,
  )
  return { onDone, store }
}

const fill = ({ bankName = '新銀行', accountName = '新商行', accountNumber = '0123-456789' } = {}) => {
  fireEvent.change(screen.getByLabelText('新的銀行名稱'), { target: { value: bankName } })
  fireEvent.change(screen.getByLabelText('新的戶名'), { target: { value: accountName } })
  fireEvent.change(screen.getByLabelText('新的帳號（數字與連字號）'), { target: { value: accountNumber } })
  fireEvent.click(screen.getByRole('button', { name: NEXT }))
}

const messages = (store) => store.getState().notification.queue.map((n) => `${n.type}:${n.message}`).join('\n')

// 確認視窗開啟時下層視窗為 aria-hidden，只剩確認視窗可被查詢
const openConfirm = async () => within(await screen.findByRole('dialog'))

describe('商戶更換收款方式', () => {
  afterEach(() => vi.resetAllMocks())

  it('顯示目前的收款帳戶', () => {
    renderDialog()
    expect(screen.getByText('000123456789')).toBeInTheDocument()
  })

  it('欄位空白、過長或帳號含其他字元時不進入確認', () => {
    renderDialog()
    fill({ bankName: '   ' })
    expect(screen.getByRole('alert')).toHaveTextContent('請輸入銀行名稱')
    fill({ accountNumber: '12AB' })
    expect(screen.getByRole('alert')).toHaveTextContent('帳號只能包含數字與連字號')
    fill({ accountNumber: '1'.repeat(51) })
    expect(screen.getByRole('alert')).toHaveTextContent('帳號不可超過 50 個字')
    expect(screen.queryByLabelText('二次驗證碼')).not.toBeInTheDocument()
  })

  it('驗證碼未滿 6 位不能送出；送出時帶去除空白的欄位與驗證碼，成功後通知仍使用原帳戶的進行中訂單筆數', async () => {
    paymentMethodsApi.change.mockResolvedValue({ id: 8, activeOrderCount: 2 })
    const { onDone, store } = renderDialog()
    fill({ bankName: ' 新銀行 ', accountNumber: ' 0123-456789 ' })
    const confirm = await openConfirm()
    expect(confirm.getByText('0123-456789')).toBeInTheDocument()
    const submit = confirm.getByRole('button', { name: CONFIRM })
    fireEvent.change(confirm.getByLabelText('二次驗證碼'), { target: { value: '12345' } })
    expect(submit).toBeDisabled()
    fireEvent.change(confirm.getByLabelText('二次驗證碼'), { target: { value: '123456' } })
    fireEvent.click(submit)

    await waitFor(() => expect(onDone).toHaveBeenCalled())
    expect(paymentMethodsApi.change).toHaveBeenCalledWith(7, {
      bankName: '新銀行', accountName: '新商行', accountNumber: '0123-456789', totpCode: '123456',
    })
    expect(messages(store)).toContain('success:已更換收款方式；仍有 2 筆進行中訂單使用原帳戶')
  })

  it('沒有進行中訂單時只顯示已更換', async () => {
    paymentMethodsApi.change.mockResolvedValue({ id: 8, activeOrderCount: 0 })
    const { onDone, store } = renderDialog()
    fill()
    const confirm = await openConfirm()
    fireEvent.change(confirm.getByLabelText('二次驗證碼'), { target: { value: '123456' } })
    fireEvent.click(confirm.getByRole('button', { name: CONFIRM }))
    await waitFor(() => expect(onDone).toHaveBeenCalled())
    const notifications = messages(store)
    expect(notifications).toContain('success:已更換收款方式')
    expect(notifications).not.toContain('進行中訂單')
  })

  it('驗證碼錯誤（400）時留在確認視窗並清空驗證碼，顯示後端訊息', async () => {
    paymentMethodsApi.change.mockRejectedValue({ response: { status: 400, data: { message: '驗證碼錯誤' } } })
    const { onDone, store } = renderDialog()
    fill()
    const confirm = await openConfirm()
    fireEvent.change(confirm.getByLabelText('二次驗證碼'), { target: { value: '123456' } })
    fireEvent.click(confirm.getByRole('button', { name: CONFIRM }))

    await waitFor(() => expect(confirm.getByLabelText('二次驗證碼')).toHaveValue(''))
    expect(onDone).not.toHaveBeenCalled()
    expect(messages(store)).toContain('error:驗證碼錯誤')
  })

  it('沒有收到回應時關閉並重新整理，避免重複送出', async () => {
    paymentMethodsApi.change.mockRejectedValue(new Error('network'))
    const { onDone } = renderDialog()
    fill()
    const confirm = await openConfirm()
    fireEvent.change(confirm.getByLabelText('二次驗證碼'), { target: { value: '123456' } })
    fireEvent.click(confirm.getByRole('button', { name: CONFIRM }))
    await waitFor(() => expect(onDone).toHaveBeenCalled())
  })
})
