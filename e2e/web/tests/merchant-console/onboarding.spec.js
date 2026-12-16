import { test, expect } from '@playwright/test'
import { env } from '../../../shared/config/env.js'
import { createConsolePassword, createMerchant } from '../../../shared/data.js'
import { merchantT, serviceT } from '../../../shared/locales.js'
import { generateTotp, wrongTotp } from '../../../shared/totp.js'
import { ConsoleHeader } from '../../pages/ConsoleHeader.js'
import { MerchantLoginPage } from '../../pages/merchant-console/LoginPage.js'
import { MerchantSetupPage } from '../../pages/merchant-console/SetupPage.js'
import { ServiceLoginPage } from '../../pages/service-console/LoginPage.js'
import { MerchantNewPage } from '../../pages/service-console/MerchantNewPage.js'

// 案例 2 與案例 3：營運後台開通的商戶，接著在商戶後台完成首次設定與登入登出
// 後面的案例沿用前面案例建立的商戶，所以依序執行
test.describe.configure({ mode: 'serial' })

const merchant = createMerchant()
const newPassword = createConsolePassword()
let temporaryPassword
let totpSecret
let lastTotpStep

const merchantHome = `${env.merchantConsoleUrl}/`

test.describe('案例 2：營運後台建立新的商戶', () => {
  test('必填欄位空白或 Email 格式錯誤時不送出', async ({ page }) => {
    const newPage = new MerchantNewPage(page)
    await new ServiceLoginPage(page).loginAsAdmin()
    await newPage.open()

    await newPage.submit()
    await expect(newPage.formError).toHaveText(serviceT('merchant.error.nameRequired'))

    await newPage.fill({ ...merchant, loginEmail: 'not-an-email' })
    await newPage.submit()
    await expect(newPage.formError).toHaveText(serviceT('merchant.error.loginEmailInvalid'))
    await expect(page).toHaveURL(`${newPage.listUrl}/new`)
  })

  test('開通商戶後取得臨時密碼，列表出現待啟用的新商戶', async ({ page }) => {
    const newPage = new MerchantNewPage(page)
    await new ServiceLoginPage(page).loginAsAdmin()
    await newPage.open()

    await newPage.fill(merchant)
    await newPage.submit()
    await expect(newPage.passwordDialog).toBeVisible()
    await expect(newPage.passwordDialog).toContainText(merchant.loginEmail)
    temporaryPassword = await newPage.takeTemporaryPassword()
    expect(temporaryPassword).not.toBe('')

    const row = page.getByRole('row').filter({ hasText: merchant.name })
    await expect(row).toBeVisible()
    await expect(row).toContainText(serviceT('merchant.status.pending'))
  })
})

test.describe('案例 3：商戶後台的登入與登出', () => {
  test('首次登入修改密碼並綁定二次驗證後進入首頁，再登出', async ({ page }) => {
    const loginPage = new MerchantLoginPage(page)
    const setupPage = new MerchantSetupPage(page)

    await loginPage.goto()
    await loginPage.login({ email: merchant.loginEmail, password: temporaryPassword })
    await expect(page).toHaveURL(setupPage.url)

    await expect(setupPage.passwordTitle).toBeVisible()
    await setupPage.changePassword(temporaryPassword, newPassword)

    await expect(setupPage.totpTitle).toBeVisible()
    totpSecret = await setupPage.generateSecret()
    expect(totpSecret).toMatch(/^[A-Z2-7]+=*$/)
    const { code, step } = await generateTotp(totpSecret)
    await setupPage.confirmTotp(code)
    lastTotpStep = step
    await expect(page).toHaveURL(merchantHome)

    await new ConsoleHeader(page, merchantT).logout()
    await expect(page).toHaveURL(loginPage.url)
    await expect(loginPage.title).toBeVisible()
  })

  test('已綁定二次驗證時，未填或填錯驗證碼都無法登入', async ({ page }) => {
    const loginPage = new MerchantLoginPage(page)
    await loginPage.goto()

    await loginPage.login({ email: merchant.loginEmail, password: newPassword })
    await expect(loginPage.formError).toHaveText(merchantT('login.otpRequired'))

    await loginPage.login({ email: merchant.loginEmail, password: newPassword, code: wrongTotp(totpSecret) })
    await expect(loginPage.submitButton).toBeEnabled()
    await expect(page).toHaveURL(loginPage.url)
  })

  test('以新密碼與驗證碼登入成功，登出後回到登入頁', async ({ page }) => {
    const loginPage = new MerchantLoginPage(page)
    const header = new ConsoleHeader(page, merchantT)

    // 後端防重放：綁定時用過的時間窗不能再用，必要時等待下一個時間窗
    const { code, step } = await generateTotp(totpSecret, { lastUsedStep: lastTotpStep })
    lastTotpStep = step
    await loginPage.goto()
    await loginPage.login({ email: merchant.loginEmail, password: newPassword, code })
    await expect(page).toHaveURL(merchantHome)
    await expect(header.menuButton).toBeVisible()

    await header.logout()
    await expect(page).toHaveURL(loginPage.url)

    await page.goto(merchantHome)
    await expect(page).toHaveURL(loginPage.url)
  })
})
