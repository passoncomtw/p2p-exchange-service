import { execFile } from 'child_process'
import { promisify } from 'util'
import { test, expect } from '@playwright/test'
import { createAppUser, createFiatDeposit, getFiatDeposit, getWallet, listLedgers, passKyc } from '../../shared/api/app.js'
import { loginAdmin } from '../../shared/api/backoffice.js'
import { env } from '../../shared/config/env.js'
import { formatUsdt } from '../../shared/data.js'
import { isSameDecimal } from '../../shared/decimal.js'
import { serviceT } from '../../shared/locales.js'
import { ServiceLoginPage } from '../../web/pages/service-console/LoginPage.js'
import { findCallbacks } from '../callback-log.js'
import { CashierPage, INVALID_OTP, VALID_OTP } from '../pages/CashierPage.js'

// 編號對應 docs/E2E-v1.md 第 4.1 節
const AMOUNT = '1000'
const PAYMENT_CALLBACK = '/webhook/ecpay/notify'
const CALLBACK_TIMEOUT = 60_000
// 後端每 60 秒處理一輪逾期訂單
const EXPIRY_TIMEOUT = 100_000

let adminToken

const createDeposit = async (method) => {
  const user = await createAppUser()
  await passKyc(adminToken, user)
  const deposit = await createFiatDeposit(user.token, { amount: AMOUNT, method })
  return { user, deposit }
}

const depositStatus = ({ user, deposit }) => getFiatDeposit(user.token, deposit.id).then((d) => d.status)

const ledgerTypes = (user) => listLedgers(user.token, 'USDT').then((list) => list.map((l) => l.type).sort())

const expectWallet = async (user, { available, frozen }) => {
  const wallet = await getWallet(user.token, 'USDT')
  expect(isSameDecimal(wallet.availableBalance, available), `可用 ${wallet.availableBalance}，預期 ${available}`).toBe(true)
  expect(isSameDecimal(wallet.frozenBalance, frozen), `鎖定 ${wallet.frozenBalance}，預期 ${frozen}`).toBe(true)
}

// 逾期時間由後端設定決定，測試直接把該筆的期限改到過去，避免等待 30 分鐘
const expireNow = (id) =>
  promisify(execFile)('psql', [
    process.env.DATABASE_URL, '-v', 'ON_ERROR_STOP=1', '-c',
    `UPDATE fiat_deposits SET expires_at = NOW() - INTERVAL '1 second' WHERE id = ${Number(id)}`,
  ])

const expectExpired = async (created) => {
  await expireNow(created.deposit.id)
  await expect.poll(() => depositStatus(created), { timeout: EXPIRY_TIMEOUT, intervals: [5_000] }).toBe('expired')
  await expectWallet(created.user, { available: 0, frozen: 0 })
}

const waitForPaymentCallback = async ({ merchantTradeNo }) => {
  const find = async () => (await findCallbacks(merchantTradeNo)).find(({ path }) => path === PAYMENT_CALLBACK)
  await expect.poll(find, { timeout: CALLBACK_TIMEOUT }).toBeDefined()
  return find()
}

test.beforeAll(async () => {
  adminToken = await loginAdmin()
})

test('E-1 至 E-4、E-7：完成 3D 驗證後入帳一次，重送通知不重複入帳，營運後台資料一致', async ({ page, context }) => {
  const created = await createDeposit('credit')
  const { user, deposit } = created
  const { lockedUsdt } = await getFiatDeposit(user.token, deposit.id)
  expect(Number(lockedUsdt)).toBeGreaterThan(0)
  await expectWallet(user, { available: 0, frozen: lockedUsdt })

  const cashier = new CashierPage(page)
  await page.goto(deposit.paymentUrl)
  await cashier.submitCard()
  await cashier.submitOtp(VALID_OTP)

  await expect.poll(() => depositStatus(created), { timeout: CALLBACK_TIMEOUT }).toBe('paid')
  const paid = await getFiatDeposit(user.token, deposit.id)
  await expectWallet(user, { available: paid.creditedUsdt, frozen: 0 })
  const ledgers = ['fiat_dep_credit', 'fiat_dep_lock', 'fiat_dep_release']
  expect(await ledgerTypes(user)).toEqual(ledgers)

  const callback = await waitForPaymentCallback(deposit)
  expect(callback.reply).toBe('1|OK')
  const resent = await fetch(`${env.apiUrl}${callback.path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: callback.body,
  })
  expect(await resent.text()).toBe('1|OK')
  await expectWallet(user, { available: paid.creditedUsdt, frozen: 0 })
  expect(await ledgerTypes(user)).toEqual(ledgers)

  const consolePage = await context.newPage()
  await new ServiceLoginPage(consolePage).loginAsAdmin()
  await consolePage.goto(`${env.serviceConsoleUrl}/wallet?tab=deposit`)
  const ecpayNo = new URLSearchParams(callback.body).get('TradeNo')
  const row = consolePage.getByRole('row').filter({ hasText: ecpayNo })
  await expect(row).toContainText(serviceT('wallet.fiatDepositStatus.credited'))
  await expect(row).toContainText(formatUsdt(paid.creditedUsdt))
  await expect(row).toContainText('1,000')
})

test('E-6：簡訊驗證碼錯誤並取消付款時不入帳，逾期後解除鎖定', async ({ page }) => {
  const created = await createDeposit('credit')
  const { user, deposit } = created
  const { lockedUsdt } = await getFiatDeposit(user.token, deposit.id)

  const cashier = new CashierPage(page)
  await page.goto(deposit.paymentUrl)
  await cashier.submitCard()
  await cashier.submitOtp(INVALID_OTP)
  await expect(cashier.otpError).toBeVisible()
  await cashier.cancelOtp()

  const callback = await waitForPaymentCallback(deposit)
  expect(new URLSearchParams(callback.body).get('RtnCode')).not.toBe('1')
  expect(callback.reply).toBe('1|OK')
  expect(await depositStatus(created)).toBe('pending')
  await expectWallet(user, { available: 0, frozen: lockedUsdt })

  await expectExpired(created)
})

for (const { title, openCashier } of [
  { title: '開啟付款頁但未付款', openCashier: true },
  { title: '從未開啟付款頁', openCashier: false },
]) {
  test(`E-5：${title}，逾期後解除鎖定`, async ({ page }) => {
    const created = await createDeposit('credit')
    if (openCashier) {
      await page.goto(created.deposit.paymentUrl)
      await expect(new CashierPage(page).creditSubmit).toBeVisible()
    }
    await expectExpired(created)
  })
}

test('ATM 取號後顯示銀行代碼、虛擬帳號與繳費期限', async ({ page }) => {
  const created = await createDeposit('atm')
  await page.goto(created.deposit.paymentUrl)
  await new CashierPage(page).requestVirtualAccount()

  const read = () => getFiatDeposit(created.user.token, created.deposit.id)
  await expect.poll(() => read().then((d) => d.virtualAccount), { timeout: CALLBACK_TIMEOUT }).toMatch(/^\d+$/)
  const deposit = await read()
  expect(deposit.bankCode).toMatch(/^\d{3}$/)
  expect(Date.parse(deposit.paymentExpireAt)).toBeGreaterThan(Date.now())
  expect(deposit.status).toBe('pending')
})
