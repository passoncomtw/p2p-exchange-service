import { test, expect } from '@playwright/test'
import { LoginPage } from '../../pages/LoginPage.js'
import { DashboardPage } from '../../pages/DashboardPage.js'

const admin = {
  username: process.env.E2E_ADMIN_USERNAME,
  password: process.env.E2E_ADMIN_PASSWORD,
}

test.describe('後台登入', () => {
  test('正確帳密登入後導向 Dashboard', async ({ page }) => {
    const loginPage = new LoginPage(page)
    const dashboardPage = new DashboardPage(page)

    await loginPage.goto()
    await loginPage.login(admin.username, admin.password)
    await dashboardPage.isLoaded()

    await expect(page).toHaveURL('/')
  })

  test('未填帳號時顯示驗證錯誤', async ({ page }) => {
    const loginPage = new LoginPage(page)

    await loginPage.goto()
    await loginPage.login('', 'anypassword')

    await expect(loginPage.errorMessage).toBeVisible()
  })

  test('未填密碼時顯示驗證錯誤', async ({ page }) => {
    const loginPage = new LoginPage(page)

    await loginPage.goto()
    await loginPage.login('admin', '')

    await expect(loginPage.errorMessage).toBeVisible()
  })

  test('錯誤帳密登入失敗停在登入頁', async ({ page }) => {
    const loginPage = new LoginPage(page)

    await loginPage.goto()
    await loginPage.login('invalid-user', 'wrong-password')

    await expect(page).toHaveURL('/login')
  })
})
