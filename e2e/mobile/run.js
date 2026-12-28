// 依分組或案例執行 App 流程，並產生 HTML 與 JUnit 報告；一個案例失敗時其餘仍會執行
// 用法：E2E_MOBILE_PLATFORM=ios node mobile/run.js smoke|regression|<案例 id>
import { existsSync } from 'fs'
import { appendFile, mkdir } from 'fs/promises'
import path from 'path'
import { fileURLToPath } from 'url'
import { env } from '../shared/config/env.js'
import { runMaestroFlow } from '../shared/maestro.js'
import { toMarkdown, writeReports } from './report.js'
import { SCENARIOS } from './scenarios.js'

const target = process.argv[2]
const scenarios = SCENARIOS.filter(({ id, group }) => target === id || target === group)
if (!scenarios.length) {
  console.error(`請指定分組或案例：smoke、regression、${SCENARIOS.map(({ id }) => id).join('、')}`)
  process.exit(1)
}
if (!env.mobile.platform) {
  console.error('未設定 E2E_MOBILE_PLATFORM（ios 或 android）')
  process.exit(1)
}

const suite = `App ${env.mobile.platform} ${target}`
const runId = new Date().toISOString().replace(/[:.]/g, '-')
const outputDir = path.join(path.dirname(fileURLToPath(import.meta.url)), 'output', `${runId}-${target}`)

const runScenario = async ({ id, name, group, run }) => {
  const flows = []
  const runFlow = async (flow, params) => {
    const flowDir = path.join(outputDir, id, path.basename(flow, '.yaml'))
    try {
      await runMaestroFlow(flow, params, { outputDir: flowDir })
    } finally {
      const reportPath = path.join(flowDir, 'report.html')
      if (existsSync(reportPath)) flows.push({ flow, reportPath })
    }
  }

  const startedAt = Date.now()
  let error
  try {
    await run(runFlow)
  } catch (cause) {
    error = cause
  }
  return { name, group, durationMs: Date.now() - startedAt, error, flows }
}

await mkdir(outputDir, { recursive: true })
const results = []
for (const scenario of scenarios) {
  const result = await runScenario(scenario)
  results.push(result)
  console.log(`${result.error ? '失敗' : '通過'}  ${result.name}（${(result.durationMs / 1000).toFixed(1)} 秒）`)
  if (result.error) console.error(result.error.message)
  // 每個案例結束就更新，執行中斷時仍保留已完成的結果
  await writeReports(outputDir, suite, results)
}

if (process.env.GITHUB_STEP_SUMMARY) await appendFile(process.env.GITHUB_STEP_SUMMARY, toMarkdown(suite, results))
console.log(`報告：${path.join(outputDir, 'index.html')}`)
process.exit(results.some(({ error }) => error) ? 1 : 0)
