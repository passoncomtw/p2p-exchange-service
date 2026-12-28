import { existsSync } from 'fs'
import { test, expect } from '@playwright/test'
import { env } from '../../../shared/config/env.js'
import { getAvailableBalance, loginAppUser, registerAppUser } from '../../../shared/api/app.js'
import { createAppPassword, createPhone, formatUsdt } from '../../../shared/data.js'
import { addDecimal, isSameDecimal } from '../../../shared/decimal.js'
import { serviceT as t } from '../../../shared/locales.js'
import { runMaestroFlow, toMaestroPattern } from '../../../shared/maestro.js'
import { ServiceLoginPage } from '../../pages/service-console/LoginPage.js'
import { MemberListPage } from '../../pages/service-console/MemberListPage.js'

const CURRENCY = 'USDT'

// 100.00 到 999.99 之間的隨機金額，避免和其他紀錄的金額巧合相同
const randomAmount = () => (100 + Math.floor(Math.random() * 90_000) / 100).toFixed(2)

// 執行 Maestro 流程，成功或失敗都把報告附加到 Playwright 報告
const runAppFlow = async (flow, params) => {
  const attachReport = (path) => test.info().attach(`Maestro：${flow}`, { path, contentType: 'text/html' })
  try {
    const { reportPath } = await runMaestroFlow(flow, params)
    await attachReport(reportPath)
  } catch (error) {
    if (error.reportPath && existsSync(error.reportPath)) await attachReport(error.reportPath)
    throw error
  }
}

// 案例 5：營運後台手動入金後，App 重開後的錢包顯示正確金額
test.describe('案例 5：營運後台手動入金，App 錢包金額正確 @cross', () => {
  test('入金後 API 餘額正確，App 重開後錢包顯示入金後金額', async ({ page }) => {
    const user = { phone: createPhone(), password: createAppPassword() }
    const amount = randomAmount()
    const mobile = env.mobile.platform
    test.info().annotations.push({ type: 'mobile', description: mobile ?? '未設定 E2E_MOBILE_PLATFORM，略過 App 驗證段' })

    const { memberId, initial } = await test.step('前置：註冊 App 使用者並查詢起始餘額', async () => {
      const registered = await registerAppUser(user)
      const token = await loginAppUser(user)
      return { memberId: registered.user.id, initial: await getAvailableBalance(token, CURRENCY) }
    })
    const expected = addDecimal(initial, amount)

    if (mobile) {
      await test.step(`App（${mobile}）：登入並確認錢包起始餘額`, () =>
        runAppFlow('flows/wallet/login-and-check-balance.yaml', {
          PHONE: user.phone,
          PASSWORD: user.password,
          EXPECTED_AVAILABLE: toMaestroPattern(formatUsdt(initial)),
        }))
    }

    await test.step('營運後台：對該會員手動入金', async () => {
      const memberPage = new MemberListPage(page)
      await new ServiceLoginPage(page).loginAsAdmin()
      await memberPage.goto()
      await expect(memberPage.row(memberId)).toBeVisible()
      await memberPage.manualDeposit(memberId, { currency: CURRENCY, amount })
      await expect(memberPage.depositDialog).toBeHidden()
      await expect(page.getByText(t('member.deposit.done', { id: memberId, amount, currency: CURRENCY }))).toBeVisible()
    })

    await test.step('API：可用餘額等於起始金額加入金金額', async () => {
      const token = await loginAppUser(user)
      const balance = await getAvailableBalance(token, CURRENCY)
      expect(isSameDecimal(balance, expected), `餘額 ${balance}，預期 ${expected}`).toBe(true)
    })

    if (mobile) {
      await test.step(`App（${mobile}）：完全關閉後重新開啟，錢包顯示入金後金額`, () =>
        runAppFlow('flows/wallet/restart-and-check-balance.yaml', {
          EXPECTED_AVAILABLE: toMaestroPattern(formatUsdt(expected)),
        }))
    }
  })
})
