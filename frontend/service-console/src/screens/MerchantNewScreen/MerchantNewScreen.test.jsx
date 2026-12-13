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
    list: vi.fn(), detail: vi.fn(), create: vi.fn(), suspend: vi.fn(), resume: vi.fn(),
  },
}))

const TEMPORARY_PASSWORD = 'Xk7mPq2rTz9wNb4c'

const VALID_FORM = {
  商戶名稱: ' 範例商行 ',
  認證主體: '範例商行有限公司',
  '統一編號（選填）': '12345678',
  聯絡人: '王小明',
  聯絡電話: '0912345678',
  '登入帳號（Email）': 'owner@example.com',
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

describe('開通商家與商家詳情', () => {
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

  it('說明送出後會顯示一次性臨時密碼', () => {
    renderNewScreen()
    expect(screen.getByText(/送出後畫面會顯示一次性臨時密碼/)).toBeInTheDocument()
    expect(screen.queryByRole('note')).not.toBeInTheDocument()
  })

  it('開通呼叫 merchants.create，臨時密碼只在對話框顯示一次、不保存，關閉後回到列表', async () => {
    merchantsApi.create.mockResolvedValue({ id: 3, loginEmail: 'owner@example.com', status: 'pending', temporaryPassword: TEMPORARY_PASSWORD })
    renderNewScreen()

    fillForm(VALID_FORM)
    fireEvent.click(screen.getByRole('button', { name: '開通並產生臨時密碼' }))

    const dialog = await screen.findByRole('dialog', { name: '臨時密碼' })
    expect(dialog).toHaveTextContent(TEMPORARY_PASSWORD)
    expect(dialog).toHaveTextContent('owner@example.com')
    fireEvent.click(screen.getByRole('button', { name: '我已記下' }))
    expect(await screen.findByText('merchant-list')).toBeInTheDocument()
    expect(merchantsApi.create).toHaveBeenCalledWith({
      name: '範例商行',
      legalEntity: '範例商行有限公司',
      taxId: '12345678',
      contactName: '王小明',
      contactPhone: '0912345678',
      loginEmail: 'owner@example.com',
    })
    expect(screen.queryByText(TEMPORARY_PASSWORD)).not.toBeInTheDocument()
    await expectNotStored(TEMPORARY_PASSWORD, consoleSpies)
  })

  it('格式不符時不送出', async () => {
    renderNewScreen()

    fillForm({ ...VALID_FORM, '統一編號（選填）': '1234' })
    fireEvent.click(screen.getByRole('button', { name: '開通並產生臨時密碼' }))

    expect(await screen.findByText('統一編號須為 8 碼數字')).toBeInTheDocument()
    expect(merchantsApi.create).not.toHaveBeenCalled()
  })

  it('聯絡電話須為 09 開頭 10 碼', () => {
    renderNewScreen()

    fillForm({ ...VALID_FORM, 聯絡電話: '02-1234-5678' })
    fireEvent.click(screen.getByRole('button', { name: '開通並產生臨時密碼' }))

    expect(screen.getByRole('alert')).toHaveTextContent('聯絡電話須為 09 開頭 10 碼')
    expect(merchantsApi.create).not.toHaveBeenCalled()
  })

  it('統一編號可留空', async () => {
    merchantsApi.create.mockResolvedValue({ id: 3 })
    renderNewScreen()

    fillForm({ ...VALID_FORM, '統一編號（選填）': '' })
    fireEvent.click(screen.getByRole('button', { name: '開通並產生臨時密碼' }))

    await waitFor(() => expect(merchantsApi.create).toHaveBeenCalledWith(expect.objectContaining({ taxId: '' })))
  })

  it('後端拒絕（名稱重複）時顯示後端訊息並留在本頁', async () => {
    merchantsApi.create.mockRejectedValue(new AxiosError('conflict', 'ERR_BAD_REQUEST', {}, null, {
      status: 409, data: { code: 409, message: '商戶名稱已存在' }, headers: {}, config: {},
    }))
    renderNewScreen()

    fillForm(VALID_FORM)
    fireEvent.click(screen.getByRole('button', { name: '開通並產生臨時密碼' }))

    expect(await screen.findByText('商戶名稱已存在')).toBeInTheDocument()
    expect(screen.queryByText('merchant-list')).not.toBeInTheDocument()
  })

  it('詳情顯示基本資料、三項統計與帳號重設按鈕', async () => {
    merchantsApi.detail.mockResolvedValue(DETAIL)
    renderWithStore(<MerchantDrawer merchantId={3} onClose={() => {}} onChanged={() => {}} />)

    expect(await screen.findByText('範例商行有限公司')).toBeInTheDocument()
    expect(screen.getByText('上架中掛單').nextSibling).toHaveTextContent('2')
    expect(screen.getByText('掛單鎖定 USDT').nextSibling).toHaveTextContent('500.00')
    expect(screen.getByText('進行中訂單').nextSibling).toHaveTextContent('3')
    expect(screen.getByRole('button', { name: '重設密碼' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重設二次驗證' })).toBeInTheDocument()
  })

  it('詳情按停權直接呼叫 merchants.suspend，不跳確認', async () => {
    merchantsApi.suspend.mockResolvedValue({})
    const onChanged = vi.fn()
    renderWithStore(<MerchantDrawer merchantId={3} onClose={() => {}} onChanged={onChanged} />)

    fireEvent.click(await screen.findByRole('button', { name: '停權' }))
    expect(screen.queryByRole('dialog', { name: '停權商家' })).not.toBeInTheDocument()
    await waitFor(() => expect(merchantsApi.suspend).toHaveBeenCalledWith(3))
    await waitFor(() => expect(onChanged).toHaveBeenCalled())
  })

  it('已停權商家顯示解除停權，按下直接呼叫 merchants.resume', async () => {
    merchantsApi.detail.mockResolvedValue({ ...DETAIL, status: 'suspended', statusBeforeSuspend: 'active' })
    merchantsApi.resume.mockResolvedValue({})
    renderWithStore(<MerchantDrawer merchantId={3} onClose={() => {}} onChanged={() => {}} />)

    fireEvent.click(await screen.findByRole('button', { name: '解除停權' }))
    await waitFor(() => expect(merchantsApi.resume).toHaveBeenCalledWith(3))
    expect(merchantsApi.suspend).not.toHaveBeenCalled()
  })
})
