import * as Notifications from 'expo-notifications';
import { expect, test, vi } from 'vitest';
import { ExpoNotificationProvider } from './ExpoNotificationProvider';

vi.mock('react-native', () => ({ Platform: { OS: 'ios' } }));
vi.mock('expo-constants', () => ({ default: { expoConfig: { extra: { eas: { projectId: 'project' } } } } }));
vi.mock('expo-device', () => ({ isDevice: false }));
vi.mock('expo-notifications', () => ({
  AndroidImportance: { HIGH: 4, DEFAULT: 3 },
  setNotificationHandler: vi.fn(),
  getExpoPushTokenAsync: vi.fn(),
}));

test('U01 模擬器不取得 token，因此不會註冊', async () => {
  expect(await new ExpoNotificationProvider().setup()).toBeNull();
  expect(Notifications.getExpoPushTokenAsync).not.toHaveBeenCalled();
});
