import { defineConfig, devices } from '@playwright/test'
import '../shared/config/env.js'

// 兩個後台的網址不同，各頁面物件自行組完整網址，這裡不設定 baseURL
export default defineConfig({
  testDir: './tests',
  // 同一檔案內的案例依序執行（商戶開通後才能測商戶登入），不同檔案可平行
  fullyParallel: false,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  // 商戶設定與 Maestro 流程會等待 TOTP 時間窗與 App 啟動
  timeout: 5 * 60_000,
  expect: { timeout: 10_000 },
  outputDir: './test-results',
  reporter: [
    ['list'],
    ['html', { open: 'never', outputFolder: './playwright-report' }],
    ['junit', { outputFile: './test-results/results.xml' }],
  ],
  use: {
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
  ],
})
