import { env } from '../../../shared/config/env.js'
import { merchantT as t } from '../../../shared/locales.js'

// 商戶首次登入的設定頁：先改密碼，再綁定二次驗證
export class MerchantSetupPage {
  constructor(page) {
    this.page = page
    this.url = `${env.merchantConsoleUrl}/setup`
    this.passwordTitle = page.getByText(t('setup.password.title'), { exact: true })
    this.totpTitle = page.getByText(t('setup.totp.title'), { exact: true })
    this.secret = page.getByTestId('totp-secret')
  }

  async changePassword(current, next) {
    await this.page.getByLabel(t('setup.password.current'), { exact: true }).fill(current)
    await this.page.getByLabel(t('setup.password.next'), { exact: true }).fill(next)
    await this.page.getByLabel(t('setup.password.confirm'), { exact: true }).fill(next)
    await this.page.getByRole('button', { name: t('setup.password.submit') }).click()
  }

  // 產生金鑰並回傳畫面上顯示的值
  async generateSecret() {
    await this.page.getByRole('button', { name: t('setup.totp.generate') }).click()
    return (await this.secret.textContent()).trim()
  }

  async confirmTotp(code) {
    await this.page.getByLabel(t('setup.totp.code'), { exact: true }).fill(code)
    await this.page.getByRole('button', { name: t('setup.totp.confirm') }).click()
  }
}
