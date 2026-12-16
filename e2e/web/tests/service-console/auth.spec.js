import { test, expect } from '@playwright/test'
import { env } from '../../../shared/config/env.js'
import { createRunId } from '../../../shared/data.js'
import { serviceT as t } from '../../../shared/locales.js'
import { ConsoleHeader } from '../../pages/ConsoleHeader.js'
import { ServiceLoginPage } from '../../pages/service-console/LoginPage.js'

// 案例 1：營運後台的登入與登出
test.describe('營運後台登入與登出', () => {
  test('正確帳密登入後進入總覽，登出後回到登入頁且無法再進入受保護頁面', async ({ page }) => {
    const loginPage = new ServiceLoginPage(page)
    const header = new ConsoleHeader(page, t)

    await loginPage.loginAsAdmin()
    await expect(header.menuButton).toBeVisible()

    await header.logout()
    await expect(page).toHaveURL(loginPage.url)
    await expect(loginPage.title).toBeVisible()

    await page.goto(`${env.serviceConsoleUrl}/members`)
    await expect(page).toHaveURL(loginPage.url)
  })

  // 使用不存在的帳號：後端以帳號計算失敗次數，對真實管理員輸錯密碼會在多次執行後鎖住帳號 15 分鐘
  test('錯誤帳密登入失敗並停留在登入頁', async ({ page }) => {
    const loginPage = new ServiceLoginPage(page)

    await loginPage.goto()
    await loginPage.login(`e2e-nobody-${createRunId()}`, 'wrong-password-1')

    await expect(loginPage.submitButton).toBeEnabled()
    await expect(page).toHaveURL(loginPage.url)
    await expect(new ConsoleHeader(page, t).menuButton).toHaveCount(0)
  })

  test('未填帳號或密碼時顯示驗證訊息', async ({ page }) => {
    const loginPage = new ServiceLoginPage(page)
    await loginPage.goto()

    await loginPage.login('', 'any-password')
    await expect(loginPage.formError).toHaveText(t('login.usernameRequired'))

    await loginPage.login(env.admin.username, '')
    await expect(loginPage.formError).toHaveText(t('login.passwordRequired'))
    await expect(page).toHaveURL(loginPage.url)
  })
})
