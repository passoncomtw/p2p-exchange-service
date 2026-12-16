import { env } from '../../../shared/config/env.js'
import { serviceT as t } from '../../../shared/locales.js'

export class MemberListPage {
  constructor(page) {
    this.page = page
    this.url = `${env.serviceConsoleUrl}/members`
    this.depositDialog = page.getByRole('dialog', { name: t('member.deposit.title') })
  }

  async goto() {
    await this.page.goto(this.url)
  }

  // 會員列表依 id 由新到舊排序，新註冊的會員在第一頁；手機號碼有遮罩，以 UID 欄定位
  row(memberId) {
    return this.page.getByRole('row').filter({ has: this.page.getByRole('cell', { name: String(memberId), exact: true }) })
  }

  async manualDeposit(memberId, { currency, amount }) {
    await this.row(memberId).getByRole('button', { name: t('member.deposit.action') }).click()
    await this.depositDialog.getByRole('tab', { name: currency, exact: true }).click()
    await this.depositDialog.getByLabel(t('member.deposit.amount'), { exact: true }).fill(amount)
    await this.depositDialog.getByRole('button', { name: t('member.deposit.confirm') }).click()
  }
}
