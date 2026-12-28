// 綠界測試站付款頁（payment-stage.ecpay.com.tw）；測試卡與簡訊碼見 https://developers.ecpay.com.tw/2856/
const CARD = {
  numbers: ['4311', '9522', '2222', '2222'],
  month: '12',
  year: '30',
  cvv: '222',
  holder: 'TEST USER',
  phone: '0912345678',
  email: 'e2e@example.com',
}

export const VALID_OTP = '1234'
export const INVALID_OTP = '9999'

export class CashierPage {
  constructor(page) {
    this.page = page
    this.noticeClose = page.locator('.simplert__close:visible')
    this.confirmButton = page.locator('.simplert__confirm:visible')
    this.creditSubmit = page.locator('#CreditPaySubmit')
    this.otpRequest = page.locator('#GetOTPPwd')
    this.otpHint = page.getByText('OTP密碼：')
    this.otpInput = page.locator('#OTP')
    this.otpSubmit = page.locator('#OTPSend')
    this.otpCancel = page.locator('#OTPCancel')
    this.otpError = page.getByText('OTP密碼錯誤')
    this.bankSelect = page.locator('#selATMBank')
    this.atmSubmit = page.locator('#ATMPaySubmit')
  }

  async submitCard() {
    for (const [index, part] of CARD.numbers.entries()) {
      await this.page.locator(`#CCpart${index + 1}`).pressSequentially(part)
    }
    await this.page.locator('#creditMM').pressSequentially(CARD.month)
    await this.page.locator('#creditYY').pressSequentially(CARD.year)
    await this.page.locator('#CreditBackThree').pressSequentially(CARD.cvv)
    await this.page.locator('#CCHolderTemp').fill(CARD.holder)
    await this.page.locator('#CellPhoneCheck').pressSequentially(CARD.phone)
    await this.page.locator('#EmailTemp').fill(CARD.email)
    // 第一次送出只會顯示測試環境提醒，關閉後再送出才進入金額確認
    await this.creditSubmit.click()
    await this.noticeClose.click()
    await this.creditSubmit.click()
    await this.confirmButton.click()
    // 測試站跳轉到 3D 驗證頁偶爾超過 30 秒
    await this.otpRequest.waitFor({ timeout: 90_000 })
    // 按鈕的處理程式在頁面載入完成後才掛上，太早點擊沒有作用
    await this.page.waitForLoadState('networkidle')
  }

  async requestVirtualAccount() {
    await this.bankSelect.selectOption({ index: 1 })
    await this.atmSubmit.click()
  }

  // 綠界模擬的發卡行 3D 驗證頁：先取得簡訊碼，才會出現輸入欄
  async submitOtp(code) {
    await this.otpRequest.click()
    await this.otpHint.waitFor()
    await this.otpInput.fill(code)
    await this.otpSubmit.click()
  }

  // 取消時頁面以 confirm 對話框再次確認
  async cancelOtp() {
    this.page.once('dialog', (dialog) => dialog.accept())
    await this.otpCancel.click()
  }
}
