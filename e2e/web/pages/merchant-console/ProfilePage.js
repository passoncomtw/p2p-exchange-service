import { env } from '../../../shared/config/env.js'
import { merchantT as t } from '../../../shared/locales.js'

export class MerchantProfilePage {
  constructor(page) {
    this.page = page
    this.url = `${env.merchantConsoleUrl}/profile`
    // 對話框的 aria-label 掛在外層容器，role=dialog 沒有名稱，所以以標題定位
    const dialog = (key) =>
      page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: t(`profile.wallet.${key}`), exact: true }) })
    this.depositDialog = dialog('deposit')
    this.withdrawDialog = dialog('withdraw')
    this.records = page.locator('section').filter({ has: page.getByRole('heading', { name: t('profile.record.title') }) }).last()
    this.withdrawError = this.withdrawDialog.getByRole('alert')
    this.withdrawSubmit = this.withdrawDialog.getByRole('button', { name: t('profile.withdraw.submit') })
  }

  async goto() {
    await this.page.goto(this.url)
  }

  // key：total、available、locked、withdrawing
  balance(key) {
    return this.page.getByText(t(`profile.wallet.${key}`), { exact: true }).locator('xpath=following-sibling::span')
  }

  record(text) {
    return this.records.getByRole('row').filter({ hasText: text })
  }

  async openDeposit() {
    await this.page.getByRole('button', { name: t('profile.wallet.deposit'), exact: true }).click()
  }

  async openWithdraw() {
    await this.page.getByRole('button', { name: t('profile.wallet.withdraw'), exact: true }).click()
  }

  async fillWithdraw({ address, amount, code }) {
    await this.withdrawDialog.getByLabel(t('profile.withdraw.addressLabel')).fill(address)
    await this.withdrawDialog.getByLabel(t('profile.withdraw.amountLabel')).fill(amount)
    await this.withdrawDialog.getByLabel(t('profile.withdraw.totpLabel')).fill(code)
  }
}
