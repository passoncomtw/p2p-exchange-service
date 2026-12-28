import axios from 'axios';
import { afterEach, vi } from 'vitest';
import logger, { LogLevel } from '@pkg/logger';

vi.mock('@react-native-async-storage/async-storage', () => ({
  default: {
    getItem: vi.fn(async () => null),
    setItem: vi.fn(async () => undefined),
    multiRemove: vi.fn(async () => undefined),
  },
}));

vi.mock('expo-secure-store', () => ({
  getItemAsync: vi.fn(async () => null),
  setItemAsync: vi.fn(async () => undefined),
  deleteItemAsync: vi.fn(async () => undefined),
}));

// 原模組會載入 expo-notifications；啟用序號為純邏輯，沿用真實實作
vi.mock('@pkg/notifications', async () => {
  const runs = await vi.importActual<typeof import('@/pkg/notifications/pushSetupRuns')>(
    '@/pkg/notifications/pushSetupRuns',
  );
  return {
    ...runs,
    invalidatePushSetupRuns: vi.fn(runs.invalidatePushSetupRuns),
    notificationManager: { setup: vi.fn(async () => null), deactivate: vi.fn(async () => undefined) },
  };
});

// 原模組會載入 react-native；導頁 action 沿用真實實作，導覽容器以假的取代
vi.mock('@react-navigation/native', async () => {
  const { StackActions } = await vi.importActual<typeof import('@react-navigation/routers')>('@react-navigation/routers');
  return {
    StackActions,
    createNavigationContainerRef: () => ({
      isReady: vi.fn(() => true),
      getCurrentRoute: vi.fn(),
      dispatch: vi.fn(),
      navigate: vi.fn(),
      goBack: vi.fn(),
    }),
  };
});

// httpClient 建立時會複製這個預設值；沒有另外指定假 adapter 的測試一律不得連線
axios.defaults.adapter = async (config) => {
  throw new Error(`測試不得發出網路請求：${config.url}`);
};

logger.setLevel(LogLevel.NONE);

afterEach(() => {
  vi.useRealTimers();
});
