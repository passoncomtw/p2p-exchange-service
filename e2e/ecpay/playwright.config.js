import { defineConfig, devices } from '@playwright/test'
import '../shared/config/env.js'

// 連到綠界測試站的測試，與本機案例分開執行；後端的 ECPAY_PUBLIC_BASE_URL 須為綠界可連入的網址
export default defineConfig({
  testDir: './tests',
  // 綠界測試特店為公用，依序執行避免集中送單
  workers: 1,
  forbidOnly: Boolean(process.env.CI),
  timeout: 5 * 60_000,
  expect: { timeout: 30_000 },
  outputDir: './output/test-results',
  reporter: [
    ['list'],
    ['html', { open: 'never', outputFolder: './output/report' }],
    ['junit', { outputFile: './output/junit.xml' }],
  ],
  use: {
    ...devices['Desktop Chrome'],
    locale: 'zh-TW',
    actionTimeout: 30_000,
    trace: 'on',
    screenshot: 'on',
  },
})
