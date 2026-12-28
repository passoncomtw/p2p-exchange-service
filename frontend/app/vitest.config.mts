import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';

const fromRoot = (relativePath: string) =>
  path.resolve(path.dirname(fileURLToPath(import.meta.url)), relativePath);

export default defineConfig({
  define: { __DEV__: 'true' },
  resolve: {
    alias: [
      { find: /^@shared$/, replacement: fromRoot('src/shared/index.ts') },
      { find: /^@pkg\//, replacement: `${fromRoot('src/pkg')}/` },
      { find: /^@frontend-pkg\//, replacement: `${fromRoot('../pkg')}/` },
      { find: /^@\//, replacement: `${fromRoot('src')}/` },
    ],
  },
  test: {
    include: ['src/**/*.test.ts'],
    setupFiles: ['src/test/setup.ts'],
    env: { EXPO_PUBLIC_API_BASE_URL: 'http://api.test' },
    mockReset: true,
    unstubEnvs: true,
    reporters: [
      'default',
      ['html', { outputDir: 'reports/html', singleFile: true }],
      ['junit', { outputFile: 'reports/junit.xml' }],
      './src/test/knownDefectsReporter.ts',
      // 自訂 reporters 後不會自動加入
      ...(process.env.GITHUB_ACTIONS ? ['github-actions'] : []),
    ],
    coverage: {
      provider: 'v8',
      reportsDirectory: 'reports/coverage',
      reporter: ['text-summary', 'html', 'json-summary'],
      reportOnFailure: true,
      include: [
        'src/navigation/store/**/*.ts',
        'src/apis/httpClient.ts',
        'src/pkg/utils/**/*.ts',
        'src/shared/validation/**/*.ts',
        'src/rules/**/*.ts',
        'src/navigation/navigationActions.ts',
        'src/utils/decimal.ts',
      ],
      exclude: ['**/*.test.ts'],
      // 以現況為下限，只升不降
      thresholds: { statements: 95, branches: 88, functions: 92, lines: 96 },
    },
  },
});
