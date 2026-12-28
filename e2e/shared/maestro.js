import { spawn } from 'child_process'
import { mkdir } from 'fs/promises'
import path from 'path'
import { fileURLToPath } from 'url'
import { env } from './config/env.js'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const MOBILE_DIR = path.resolve(__dirname, '../mobile')

// 與 frontend/app/app.json 一致，兩個平台的識別碼不同
export const APP_IDS = {
  ios: 'com.passontw.tokenwallet',
  android: 'com.passon.ecoinwallet',
}

const createOutputDir = (flow) =>
  path.join(MOBILE_DIR, 'output', `${Date.now()}-${path.basename(flow, '.yaml')}`)

/**
 * 以 Maestro CLI 執行 e2e/mobile 下的流程，成功或失敗都在 outputDir 留下 HTML 報告。
 * flow 為相對於 e2e/mobile 的路徑，params 會以 -e KEY=VALUE 傳入流程。
 * 失敗時丟出錯誤，附上輸出與 reportPath。
 */
export const runMaestroFlow = async (
  flow,
  params = {},
  { platform = env.mobile.platform, outputDir = createOutputDir(flow) } = {},
) => {
  if (!platform) throw new Error('未設定 E2E_MOBILE_PLATFORM（ios 或 android）')

  await mkdir(outputDir, { recursive: true })
  const reportPath = path.join(outputDir, 'report.html')
  const deviceArgs = ['--platform', platform, ...(env.mobile.device ? ['--device', env.mobile.device] : [])]
  const paramArgs = Object.entries({ APP_ID: APP_IDS[platform], ...params })
    .flatMap(([key, value]) => ['-e', `${key}=${value}`])
  const reportArgs = ['--format', 'HTML-DETAILED', '--output', reportPath, '--test-output-dir', outputDir]
  const args = [...deviceArgs, 'test', ...paramArgs, ...reportArgs, flow]

  return new Promise((resolve, reject) => {
    const child = spawn('maestro', args, { cwd: MOBILE_DIR })
    let output = ''
    child.stdout.on('data', (chunk) => { output += chunk })
    child.stderr.on('data', (chunk) => { output += chunk })
    child.on('error', (error) => reject(new Error(`無法執行 maestro：${error.message}（請先安裝 Maestro CLI）`)))
    child.on('close', (code) => {
      if (code === 0) resolve({ output, outputDir, reportPath })
      else {
        const message = `Maestro 流程 ${flow} 失敗（exit ${code}），報告與截圖在 ${outputDir}\n${output}`
        reject(Object.assign(new Error(message), { reportPath }))
      }
    })
  })
}

// Maestro 的 text 選擇器是正規表示式，傳入畫面文字前先跳脫特殊字元（例如遮罩號碼的 *）
export const toMaestroPattern = (text) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
