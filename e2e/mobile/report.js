import { writeFile } from 'fs/promises'
import path from 'path'

// Maestro 一次只能輸出一種報告格式；流程以 HTML 輸出，JUnit 與總覽由執行結果產生，不重跑流程

const ESCAPES = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }
// XML 1.0 不接受的控制字元（Maestro 輸出含 ANSI 色碼）
const CONTROL_CHARS = /\u001b\[[0-9;]*[A-Za-z]|[\u0000-\u0008\u000b\u000c\u000e-\u001f]/g
const escape = (text) => String(text).replace(CONTROL_CHARS, '').replace(/[&<>"]/g, (char) => ESCAPES[char])

const seconds = (ms) => (ms / 1000).toFixed(1)
const countFailures = (results) => results.filter(({ error }) => error).length

const toJUnit = (suite, results) => {
  const cases = results.map(({ name, group, durationMs, error }) => {
    const failure = error ? `<failure message="${escape(error.message.split('\n')[0])}">${escape(error.message)}</failure>` : ''
    return `    <testcase classname="${escape(group)}" name="${escape(name)}" time="${seconds(durationMs)}">${failure}</testcase>`
  })
  const total = results.reduce((sum, { durationMs }) => sum + durationMs, 0)
  const counts = `tests="${results.length}" failures="${countFailures(results)}" time="${seconds(total)}"`
  return [
    '<?xml version="1.0" encoding="UTF-8"?>',
    `<testsuites ${counts}>`,
    `  <testsuite name="${escape(suite)}" ${counts}>`,
    ...cases,
    '  </testsuite>',
    '</testsuites>',
    '',
  ].join('\n')
}

const toHtml = (suite, results, dir) => {
  const rows = results.map(({ name, group, durationMs, error, flows }) => {
    const links = flows
      .map(({ flow, reportPath }) => `<a href="${escape(path.relative(dir, reportPath))}">${escape(flow)}</a>`)
      .join('<br>')
    const detail = error ? `<details><summary>錯誤內容</summary><pre>${escape(error.message)}</pre></details>` : ''
    return `<tr class="${error ? 'fail' : 'pass'}"><td>${escape(group)}</td><td>${escape(name)}${detail}</td>`
      + `<td>${error ? '失敗' : '通過'}</td><td>${seconds(durationMs)} 秒</td><td>${links}</td></tr>`
  })
  return `<!doctype html>
<html lang="zh-Hant">
<meta charset="utf-8">
<title>${escape(suite)}</title>
<style>
body { font-family: sans-serif; margin: 24px; color: #1f2933; }
table { border-collapse: collapse; width: 100%; }
th, td { border: 1px solid #d5dbe1; padding: 8px; text-align: left; vertical-align: top; }
.pass td:nth-child(3) { color: #16794a; }
.fail td:nth-child(3) { color: #b42318; }
pre { white-space: pre-wrap; }
</style>
<h1>${escape(suite)}</h1>
<p>共 ${results.length} 項，失敗 ${countFailures(results)} 項</p>
<table>
<tr><th>分組</th><th>案例</th><th>結果</th><th>耗時</th><th>Maestro 報告</th></tr>
${rows.join('\n')}
</table>
</html>
`
}

/** 寫出 index.html 與 junit.xml */
export const writeReports = async (dir, suite, results) => {
  await writeFile(path.join(dir, 'junit.xml'), toJUnit(suite, results))
  await writeFile(path.join(dir, 'index.html'), toHtml(suite, results, dir))
}

/** GitHub Actions 執行摘要用的表格 */
export const toMarkdown = (suite, results) => [
  `## ${suite}`,
  '',
  '| 案例 | 結果 | 耗時 |',
  '|---|---|---|',
  ...results.map(({ name, durationMs, error }) => `| ${name} | ${error ? '失敗' : '通過'} | ${seconds(durationMs)} 秒 |`),
  '',
  '',
].join('\n')
