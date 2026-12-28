import { test, expect } from '@playwright/test'
import { loginAdmin } from '../../../shared/api/backoffice.js'
import { activateMerchant, fundMerchant } from '../../../shared/api/merchant.js'
import { createRunId } from '../../../shared/data.js'
import { merchantT as t, serviceT } from '../../../shared/locales.js'
import { generateTotp } from '../../../shared/totp.js'
import { createTronAddress } from '../../../shared/tron.js'
import { MerchantLoginPage } from '../../pages/merchant-console/LoginPage.js'
import { MerchantProfilePage } from '../../pages/merchant-console/ProfilePage.js'
import { ServiceLoginPage } from '../../pages/service-console/LoginPage.js'
import { WithdrawalPage } from '../../pages/service-console/WithdrawalPage.js'

// 案例 6：商戶充值與提幣。後端須設定充值擴充公鑰與熱錢包（見 .env.example）；提幣金額超過自動通過門檻，不會廣播到鏈上
test.describe.configure({ mode: 'serial' })

const TRON_ADDRESS = /^T[1-9A-HJ-NP-Za-km-z]{33}$/
const WITHDRAW_AMOUNT = '150'
const rejectReason = `E2E 駁回 ${createRunId()}`
const toAddress = createTronAddress()

let merchant
let otherMerchant
let page
let profile

// 後端防重放：同一個時間窗的驗證碼只能用一次，所以記錄每位商戶上次使用的時間窗
const nextCode = async (account) => {
  const { code, step } = await generateTotp(account.totpSecret, { lastUsedStep: account.lastTotpStep })
  account.lastTotpStep = step
  return code
}

const openProfile = async (target, account) => {
  const loginPage = new MerchantLoginPage(target)
  await loginPage.goto()
  await loginPage.login({ email: account.email, password: account.password, code: await nextCode(account) })
  await expect(loginPage.submitButton).toHaveCount(0)
  const profilePage = new MerchantProfilePage(target)
  await profilePage.goto()
  return profilePage
}

const depositAddress = async (profilePage) => {
  await profilePage.openDeposit()
  const address = profilePage.depositDialog.getByText(TRON_ADDRESS)
  await expect(address).toBeVisible()
  await expect(profilePage.depositDialog.getByRole('img', { name: t('profile.deposit.qrCode') })).toBeVisible()
  await expect(profilePage.depositDialog.getByText(t('profile.deposit.memo'))).toHaveCount(0)
  const text = await address.textContent()
  await profilePage.depositDialog.getByRole('button', { name: t('common.close') }).click()
  return text
}

const expectBalances = async (balances) => {
  for (const [key, value] of Object.entries(balances)) await expect(profile.balance(key)).toHaveText(value)
}

test.beforeAll(async ({ browser }) => {
  const adminToken = await loginAdmin()
  merchant = await activateMerchant(adminToken)
  otherMerchant = await activateMerchant(adminToken)
  await fundMerchant(adminToken, merchant.token)
  await fundMerchant(adminToken, merchant.token)
  page = await browser.newPage()
  profile = await openProfile(page, merchant)
})

test.afterAll(() => page?.close())

test('充值視窗顯示專屬地址與 QR Code，重複開啟為同一個地址', async () => {
  const address = await depositAddress(profile)
  expect(await depositAddress(profile)).toBe(address)
})

test('提幣金額超過可用額度時無法送出', async () => {
  await expectBalances({ total: '200.00', available: '200.00', withdrawing: '0.00' })
  await profile.openWithdraw()
  await profile.fillWithdraw({ address: toAddress, amount: '200.01', code: '000000' })
  await expect(profile.withdrawError).toHaveText(t('profile.withdraw.error.overAvailable'))
  await expect(profile.withdrawSubmit).toBeDisabled()
  await profile.withdrawDialog.getByRole('button', { name: t('common.cancel') }).click()
})

test('提幣送出後鎖定金額並等待人工審核', async () => {
  await profile.openWithdraw()
  await profile.fillWithdraw({ address: toAddress, amount: WITHDRAW_AMOUNT, code: await nextCode(merchant) })
  await profile.withdrawSubmit.click()

  await expect(profile.withdrawDialog).toHaveCount(0)
  await expect(profile.record(t('profile.record.status.withdraw.reviewing'))).toHaveCount(1)
  await expect(profile.records.getByTitle(toAddress)).toBeVisible()
  await expectBalances({ total: '200.00', available: '50.00', withdrawing: '150.00' })
})

test('其他商戶看不到這筆紀錄，且充值地址不同', async ({ page: otherPage }) => {
  const other = await openProfile(otherPage, otherMerchant)
  await expect(other.balance('total')).toHaveText('0.00')
  await expect(other.records.getByTitle(toAddress)).toHaveCount(0)
  expect(await depositAddress(other)).not.toBe(await depositAddress(profile))
})

test('營運駁回後全額退回可用，並顯示駁回原因', async ({ page: servicePage }) => {
  await new ServiceLoginPage(servicePage).loginAsAdmin()
  const withdrawals = new WithdrawalPage(servicePage)
  await withdrawals.goto()
  await withdrawals.reject(toAddress, rejectReason)
  await expect(withdrawals.row(toAddress)).toContainText(serviceT('wallet.withdrawalStatus.rejected'))

  await profile.goto()
  await expect(profile.record(rejectReason)).toContainText(t('profile.record.status.withdraw.rejected'))
  await expectBalances({ total: '200.00', available: '200.00', withdrawing: '0.00' })
})
