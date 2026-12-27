import { appendFileSync, mkdirSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import type { Reporter, TestCase, TestModule } from 'vitest/node';

const OUTPUT_FILE = 'reports/known-defects.md';

const STATUS_LABELS: Record<string, string> = {
  passed: '缺陷仍在',
  failed: '已修好，請移除 test.fails',
};

const statusOf = (testCase: TestCase) => STATUS_LABELS[testCase.result().state] ?? '未執行';

const caseIdOf = (testCase: TestCase) => testCase.name.split(' ')[0];

function toMarkdown(defects: TestCase[]): string {
  const caseCount = new Set(defects.map(caseIdOf)).size;
  const rows = defects.map((testCase) => `| ${testCase.name.replaceAll('|', '\\|')} | ${statusOf(testCase)} |`);
  return [
    '## 已知缺陷',
    '',
    `共 ${caseCount} 個案例、${defects.length} 組輸入，以 \`test.fails\` 標記。`,
    '',
    '| 案例 | 狀態 |',
    '|---|---|',
    ...rows,
    '',
  ].join('\n');
}

/** 其他報告把 test.fails 顯示為一般通過，因此另外列出已知缺陷 */
export default class KnownDefectsReporter implements Reporter {
  onTestRunEnd(testModules: ReadonlyArray<TestModule>) {
    const defects = testModules
      .flatMap((testModule) => [...testModule.children.allTests()])
      .filter((testCase) => testCase.options.fails)
      .sort((a, b) => a.name.localeCompare(b.name));
    const markdown = toMarkdown(defects);

    mkdirSync(path.dirname(OUTPUT_FILE), { recursive: true });
    writeFileSync(OUTPUT_FILE, markdown);
    if (process.env.GITHUB_STEP_SUMMARY) {
      appendFileSync(process.env.GITHUB_STEP_SUMMARY, `${markdown}\n`);
    }
  }
}
