// 只測畫面（*.test.tsx）；邏輯測試（*.test.ts）由 Vitest 執行，見 vitest.config.mts
const path = require('node:path');

process.env.EXPO_PUBLIC_API_BASE_URL = 'http://api.test';

const REPORT_DIR = 'reports/screens';

/** @type {import('jest').Config} */
module.exports = {
  preset: 'jest-expo',
  testMatch: ['<rootDir>/src/**/*.test.tsx'],
  setupFilesAfterEnv: ['<rootDir>/src/test/jestSetup.ts'],
  moduleNameMapper: {
    '^@shared$': '<rootDir>/src/shared/index.ts',
    '^@pkg/(.*)$': '<rootDir>/src/pkg/$1',
    '^@frontend-pkg/(.*)$': '<rootDir>/../pkg/$1',
    '^@/(.*)$': '<rootDir>/src/$1',
  },
  // frontend/pkg 在 App 目錄外，套件仍由 App 的 node_modules 解析
  modulePaths: [path.join(__dirname, 'node_modules')],
  transformIgnorePatterns: [
    '/node_modules/(?!(react-native|@react-native|expo|@expo|@expo-google-fonts|@react-navigation|react-redux|@reduxjs/toolkit|immer|redux)(/|-))',
    '/node_modules/react-native-reanimated/plugin/',
    '/node_modules/@react-native/babel-preset/',
  ],
  restoreMocks: true,
  reporters: [
    'default',
    [
      'jest-html-reporter',
      {
        outputPath: `${REPORT_DIR}/index.html`,
        pageTitle: 'App 畫面元件測試',
        includeFailureMsg: true,
        includeConsoleLog: true,
      },
    ],
    ['jest-junit', { outputDirectory: REPORT_DIR, outputName: 'junit.xml' }],
    ...(process.env.GITHUB_ACTIONS ? [['github-actions', { silent: false }]] : []),
  ],
  collectCoverageFrom: ['src/navigation/screens/**/*.tsx', 'src/components/**/*.tsx', '!**/*.test.tsx'],
  coverageDirectory: `${REPORT_DIR}/coverage`,
  coverageReporters: ['text-summary', 'html', 'json-summary'],
};
