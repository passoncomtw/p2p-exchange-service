// 兩個後台共用的頁首帳號選單（翻譯 key 相同，各自傳入自己的翻譯函式）
export class ConsoleHeader {
  constructor(page, t) {
    this.page = page
    this.menuButton = page.getByRole('button', { name: t('header.openMenu') })
    this.logoutItem = page.getByRole('menuitem', { name: t('header.logout') })
  }

  async logout() {
    await this.menuButton.click()
    await this.logoutItem.click()
  }
}
