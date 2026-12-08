export class LoginPage {
  constructor(page) {
    this.page = page
    this.usernameInput = page.locator('#login-username')
    this.passwordInput = page.locator('#login-password')
    this.submitButton = page.locator('button[type="submit"]')
    this.errorMessage = page.locator('[role="alert"]')
  }

  async goto() {
    await this.page.goto('/login')
  }

  async login(username, password) {
    await this.usernameInput.fill(username)
    await this.passwordInput.fill(password)
    await this.submitButton.click()
  }
}
