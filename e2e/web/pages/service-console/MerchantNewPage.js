import { env } from '../../../shared/config/env.js'
import { serviceT as t } from '../../../shared/locales.js'

const FIELDS = ['name', 'legalEntity', 'taxId', 'contactName', 'contactPhone', 'loginEmail']

export class MerchantNewPage {
  constructor(page) {
    this.page = page
    this.listUrl = `${env.serviceConsoleUrl}/merchants`
    this.createLink = page.getByRole('link', { name: t('merchant.create') })
    this.submitButton = page.getByRole('button', { name: t('merchant.submit') })
    this.formError = page.locator('form').getByRole('alert')
    this.passwordDialog = page.getByRole('dialog', { name: t('admin.temporaryPassword.title') })
    this.temporaryPassword = this.passwordDialog.getByTestId('temporary-password')
    this.doneButton = this.passwordDialog.getByRole('button', { name: t('admin.temporaryPassword.done') })
  }

  // 從商戶列表的「開通商家」按鈕進入
  async open() {
    await this.page.goto(this.listUrl)
    await this.createLink.click()
    await this.page.waitForURL(`${this.listUrl}/new`)
  }

  field(name) {
    return this.page.getByLabel(t(`merchant.form.${name}`), { exact: true })
  }

  async fill(merchant) {
    for (const name of FIELDS) {
      await this.field(name).fill(merchant[name] ?? '')
    }
  }

  async submit() {
    await this.submitButton.click()
  }

  // 臨時密碼只在對話框顯示一次，關閉後回到列表
  async takeTemporaryPassword() {
    const password = (await this.temporaryPassword.textContent()).trim()
    await this.doneButton.click()
    await this.page.waitForURL(this.listUrl)
    return password
  }
}
