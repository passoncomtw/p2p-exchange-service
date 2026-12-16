import { env } from '../../../shared/config/env.js'
import { merchantT as t } from '../../../shared/locales.js'

export class MerchantLoginPage {
  constructor(page) {
    this.page = page
    this.url = `${env.merchantConsoleUrl}/login`
    this.title = page.getByText(t('login.title'), { exact: true })
    this.emailInput = page.getByLabel(t('login.emailLabel'), { exact: true })
    this.passwordInput = page.getByLabel(t('login.passwordLabel'), { exact: true })
    this.codeInput = page.getByLabel(t('login.otpLabel'), { exact: true })
    this.submitButton = page.getByRole('button', { name: t('login.submit'), exact: true })
    this.formError = page.locator('form').getByRole('alert')
  }

  async goto() {
    await this.page.goto(this.url)
  }

  async login({ email, password, code = '' }) {
    await this.emailInput.fill(email)
    await this.passwordInput.fill(password)
    await this.codeInput.fill(code)
    await this.submitButton.click()
  }
}
