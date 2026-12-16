import { env } from '../../../shared/config/env.js'
import { serviceT as t } from '../../../shared/locales.js'

export class ServiceLoginPage {
  constructor(page) {
    this.page = page
    this.url = `${env.serviceConsoleUrl}/login`
    this.title = page.getByText(t('login.title'), { exact: true })
    this.usernameInput = page.getByLabel(t('login.usernameLabel'), { exact: true })
    this.passwordInput = page.getByLabel(t('login.passwordLabel'), { exact: true })
    this.submitButton = page.getByRole('button', { name: t('login.submit'), exact: true })
    this.formError = page.locator('form').getByRole('alert')
  }

  async goto() {
    await this.page.goto(this.url)
  }

  async login(username, password) {
    await this.usernameInput.fill(username)
    await this.passwordInput.fill(password)
    await this.submitButton.click()
  }

  async loginAsAdmin() {
    await this.goto()
    await this.login(env.admin.username, env.admin.password)
    await this.page.waitForURL(`${env.serviceConsoleUrl}/`)
  }
}
