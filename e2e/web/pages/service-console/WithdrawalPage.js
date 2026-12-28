import { env } from '../../../shared/config/env.js'
import { serviceT as t } from '../../../shared/locales.js'

export class WithdrawalPage {
  constructor(page) {
    this.page = page
    this.url = `${env.serviceConsoleUrl}/wallet?tab=withdraw`
    this.rejectDialog = page.getByRole('dialog')
  }

  async goto() {
    await this.page.goto(this.url)
  }

  // 地址在畫面上縮寫，完整地址放在 title
  row(address) {
    return this.page.getByRole('row').filter({ has: this.page.getByTitle(address, { exact: true }) })
  }

  async reject(address, reason) {
    await this.row(address).getByRole('button', { name: t('wallet.reject'), exact: true }).click()
    await this.rejectDialog.getByLabel(t('wallet.rejectDialog.reason')).fill(reason)
    await this.rejectDialog.getByRole('button', { name: t('wallet.rejectDialog.confirm') }).click()
  }
}
