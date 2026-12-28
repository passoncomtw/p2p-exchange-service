import '@/i18n';
import { resetNavigation } from './navigationMock';

// 畫面單獨掛載、沒有導覽容器：視為一直在焦點上，離開焦點等同卸載
jest.mock('@react-navigation/native', () => {
  const { useEffect } = jest.requireActual<typeof import('react')>('react');
  const { navigation, route } = jest.requireActual<typeof import('./navigationMock')>('./navigationMock');
  return {
    useNavigation: () => navigation,
    useRoute: () => route,
    useFocusEffect: (effect: () => void | (() => void)) => useEffect(effect, [effect]),
  };
});

jest.mock('react-native-safe-area-context', () => ({
  useSafeAreaInsets: () => ({ top: 0, right: 0, bottom: 0, left: 0 }),
}));

beforeEach(resetNavigation);

afterEach(() => {
  jest.useRealTimers();
});
