export class DashboardPage {
  constructor(page) {
    this.page = page
  }

  async isLoaded() {
    await this.page.waitForURL('/')
  }
}
