import { Provider } from 'react-redux'
import { MemoryRouter, Route, Routes } from 'react-router'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { AxiosError } from 'axios'
import 'src/i18n'
import { merchantsApi } from 'src/apis/merchants'
import store, { persistor } from 'src/store/index'
import MerchantNewScreen from 'src/screens/MerchantNewScreen'
import { MerchantDrawer } from 'src/screens/MerchantListScreen/MerchantDrawer'

vi.mock('src/apis/merchants', () => ({
  merchantsApi: {
    list: vi.fn(), detail: vi.fn(), create: vi.fn(), suspend: vi.fn(), resume: vi.fn(), resetPassword: vi.fn(), resetTotp: vi.fn(),
  },
}))

const TEMPORARY_PASSWORD = 'Xk7mPq2rTz9wNb4c'

const VALID_FORM = {
  商戶名稱: ' 範例商行 ',
  認證主體: '範例商行有限公司',
  統一編號: '12345678',
  聯絡人: '王小明',
  聯絡電話: '0912345678',
  '登入 Email': 'owner@example.com',
}

const DETAIL = {
  id: 3,
  name: '範例商行',
  legalEntity: '範例商行有限公司',
  taxId: '12345678',
  contactName: '王小明',
  contactPhone: '0912345678',
  loginEmail: 'owner@example.com',
  status: 'active',
  statusBeforeSuspend: '',
  mustChangePassword: false,
  totpBound: true,
  createdAt: '2026-12-09T08:00:00Z',
  updatedAt: '2026-12-09T08:00:00Z',
  stats: { activeListings: 2, pausedListings: 0, lockedAmount: '500.000000000000000000', matchedOrders: 1, paidOrders: 2 },
  recentDeposits: [],
  recentWithdrawals: [],
}

const consoleMethods = ['log', 'info', 'warn', 'error', 'debug']

// 臨時密碼不可出現在 store（會被保存）、localStorage 或 console
const expectNotStored = async (secret, consoleSpies) => {
  await persistor.flush()
  expect(JSON.stringify(store.getState())).not.toContain(secret)
  expect(Object.values(localStorage).join('\n')).not.toContain(secret)
  consoleSpies.forEach((spy) => expect(JSON.stringify(spy.mock.calls)).not.toContain(secret))
}

const renderWithStore = (ui, path = '/') => render(
  <Provider store={store}>
    <MemoryRouter initialEntries={[path]}>{ui}</MemoryRouter>
  </Provider>,
)

describe('開通商家與重設密碼：臨時密碼只顯示在對話框', () => {
  let consoleSpies

  beforeEach(() => {
    consoleSpies = consoleMethods.map((method) => vi.spyOn(console, method))
  })

  afterEach(() => {
    consoleSpies.forEach((spy) => spy.mockRestore())
    vi.clearAllMocks()
    localStorage.clear()
  })

  const fillForm = (values) => {
    Object.entries(values).forEach(([label, value]) => {
      fireEvent.change(screen.getByLabelText(label), { target: { value } })
    })
  }

  const renderNewScreen = () => renderWithStore(
    <Routes>
      <Route path="/merchants/new" element={<MerchantNewScreen />} />
      <Route path="/merchants" element={<div>merchant-list</div>} />
    </Routes>,
    '/merchants/new',
  )

  it('開通成功後顯示一次臨時密碼，關閉後回到列表且不留存', async () => {
    merchantsApi.create.mockResolvedValue({ id: 3, loginEmail: 'owner@example.com', status: 'pending', temporaryPassword: TEMPORARY_PASSWORD })
    renderNewScreen()

    fillForm(VALID_FORM)
    fireEvent.click(screen.getByRole('button', { name: '開通並產生初始密碼' }))

    expect(await screen.findByText(TEMPORARY_PASSWORD)).toBeInTheDocument()
    expect(merchantsApi.create).toHaveBeenCalledWith({
      name: '範例商行',
      legalEntity: '範例商行有限公司',
      taxId: '12345678',
      contactName: '王小明',
      contactPhone: '0912345678',
      loginEmail: 'owner@example.com',
    })
    await expectNotStored(TEMPORARY_PASSWORD, consoleSpies)

    fireEvent.click(screen.getByRole('button', { name: '我已記下' }))
    expect(await screen.findByText('merchant-list')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByText(TEMPORARY_PASSWORD)).not.toBeInTheDocument())
    await expectNotStored(TEMPORARY_PASSWORD, consoleSpies)
  })

  it('格式不符時不送出', async () => {
    renderNewScreen()

    fillForm({ ...VALID_FORM, 統一編號: '1234' })
    fireEvent.click(screen.getByRole('button', { name: '開通並產生初始密碼' }))

    expect(await screen.findByText('統一編號須為 8 碼數字')).toBeInTheDocument()
    expect(merchantsApi.create).not.toHaveBeenCalled()
  })

  it('後端拒絕（名稱重複）時顯示後端訊息', async () => {
    merchantsApi.create.mockRejectedValue(new AxiosError('conflict', 'ERR_BAD_REQUEST', {}, null, {
      status: 409, data: { code: 409, message: '商戶名稱已存在' }, headers: {}, config: {},
    }))
    renderNewScreen()

    fillForm(VALID_FORM)
    fireEvent.click(screen.getByRole('button', { name: '開通並產生初始密碼' }))

    expect(await screen.findByText('商戶名稱已存在')).toBeInTheDocument()
  })

  it('重設密碼的臨時密碼只顯示在對話框，關閉後清除', async () => {
    merchantsApi.detail.mockResolvedValue(DETAIL)
    merchantsApi.resetPassword.mockResolvedValue({ id: 3, loginEmail: 'owner@example.com', status: 'pending', temporaryPassword: TEMPORARY_PASSWORD })
    renderWithStore(<MerchantDrawer merchantId={3} onClose={() => {}} onChanged={() => {}} />)

    fireEvent.click(await screen.findByRole('button', { name: '重設密碼' }))
    fireEvent.click(within(await screen.findByRole('dialog', { name: '重設商家密碼' })).getByRole('button', { name: '重設密碼' }))

    expect(await screen.findByText(TEMPORARY_PASSWORD)).toBeInTheDocument()
    expect(merchantsApi.resetPassword).toHaveBeenCalledWith(3)
    await expectNotStored(TEMPORARY_PASSWORD, consoleSpies)

    fireEvent.click(screen.getByRole('button', { name: '我已記下' }))
    await waitFor(() => expect(screen.queryByText(TEMPORARY_PASSWORD)).not.toBeInTheDocument())
  })

  it('停權確認視窗顯示重新取得的待付款與待放行筆數', async () => {
    merchantsApi.detail
      .mockResolvedValueOnce(DETAIL)
      .mockResolvedValue({ ...DETAIL, stats: { ...DETAIL.stats, matchedOrders: 3, paidOrders: 4 } })
    merchantsApi.suspend.mockResolvedValue({})
    const onChanged = vi.fn()
    renderWithStore(<MerchantDrawer merchantId={3} onClose={() => {}} onChanged={onChanged} />)

    fireEvent.click(await screen.findByRole('button', { name: '停權' }))
    const dialog = await screen.findByRole('dialog', { name: '停權商家' })
    expect(dialog).toHaveTextContent('待買家付款 3 筆、待放行 4 筆')

    fireEvent.click(within(dialog).getByRole('button', { name: '停權' }))
    await waitFor(() => expect(merchantsApi.suspend).toHaveBeenCalledWith(3))
    await waitFor(() => expect(onChanged).toHaveBeenCalled())
  })
})
