import 'react-native-reanimated';
import './i18n';
import { DefaultTheme } from '@react-navigation/native';
import { useFonts } from 'expo-font';
import * as SplashScreen from 'expo-splash-screen';
import * as React from 'react';
import { StatusBar } from 'expo-status-bar';
import { ActivityIndicator, View } from 'react-native';
import { Provider } from 'react-redux';
import { PersistGate } from 'redux-persist/integration/react';

import { colors, fontAssets } from './theme';
import { V1Navigation } from './navigation/v1';
import { store, persistor } from './navigation/store/configureStore';
import { resetTransient } from './navigation/store/slices/authSlices';
import { setStoreRef } from './apis';
import { useAppSelector } from './navigation/store/hooks';
import { usePushNotifications } from './hooks/usePushNotifications';
import { useAppWebSocket } from './hooks/useAppWebSocket';
import { NotificationHandler } from './components/NotificationHandler';

SplashScreen.preventAutoHideAsync();

// 設定 Redux store 引用，讓 httpClient 可以從 store 讀取 token
setStoreRef(store);

function AppInner({ theme }: { theme: typeof DefaultTheme }) {
  const isAuthenticated = useAppSelector((state) => state.auth.isAuthenticated);
  usePushNotifications(isAuthenticated);
  useAppWebSocket();

  return (
    <>
      <StatusBar style="dark" />
      <NotificationHandler />
      <V1Navigation
        theme={theme}
        onReady={() => {
          SplashScreen.hideAsync();
        }}
      />
    </>
  );
}

export function App() {
  const [loaded, fontError] = useFonts({
    SpaceMono: require('./assets/fonts/SpaceMono-Regular.ttf'),
    ...fontAssets,
  });

  // 字型載入失敗時退回系統字型，不讓畫面停在啟動頁
  if (!loaded && !fontError) {
    // Async font loading only occurs in development.
    return null;
  }

  // 設計稿僅有淺色版
  const theme = {
    ...DefaultTheme,
    colors: { ...DefaultTheme.colors, primary: colors.primary, background: colors.bgContent },
  };

  return (
    <Provider store={store}>
      <PersistGate
        loading={
          <View style={{ flex: 1, justifyContent: 'center', alignItems: 'center', backgroundColor: colors.bgContent }}>
            <ActivityIndicator size="large" color={colors.primary} />
          </View>
        }
        persistor={persistor}
        onBeforeLift={() => { store.dispatch(resetTransient()); }}
      >
        <AppInner theme={theme} />
      </PersistGate>
    </Provider>
  );
}
