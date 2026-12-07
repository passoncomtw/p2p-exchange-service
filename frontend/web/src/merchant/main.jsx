import i18n from 'src/i18n'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Provider } from 'react-redux'
import { PersistGate } from 'redux-persist/integration/react'
import { HashRouter } from 'react-router'
import { ThemeProvider } from '@mui/material/styles'
import CssBaseline from '@mui/material/CssBaseline'
import theme from 'src/theme'
import { GlobalLoading } from 'src/components/GlobalLoading'
import { NotificationHandler } from 'src/components/NotificationHandler'
import server from 'src/merchant/apis/client'
import store, { persistor } from 'src/merchant/store'
import { signOut } from 'src/merchant/authSlice'
import AppRoutes from 'src/merchant/routes'
import 'src/index.css'

// 商家後台僅提供繁體中文；不寫入 localStorage，避免改到營運後台的語系設定
i18n.addResourceBundle('zh-TW', 'translation', {
  merchant: { profileMockNotice: '商戶資料（登入帳號除外）與新台幣結算為示意資料；錢包與充提紀錄為實際資料。' },
}, true, true)
i18n.changeLanguage('zh-TW')

// 登入逾期時回到登入頁
server.interceptors.response.use(undefined, (error) => {
  if (error.response?.status === 401 && store.getState().auth.isAuth) store.dispatch(signOut())
  return Promise.reject(error)
})

// 使用 HashRouter：靜態主機只需提供 merchant.html，重新整理不會落到營運後台
createRoot(document.getElementById('root')).render(
  <StrictMode>
    <Provider store={store}>
      <PersistGate loading={null} persistor={persistor}>
        <ThemeProvider theme={theme}>
          <CssBaseline />
          <HashRouter>
            <NotificationHandler />
            <GlobalLoading />
            <AppRoutes />
          </HashRouter>
        </ThemeProvider>
      </PersistGate>
    </Provider>
  </StrictMode>,
)
