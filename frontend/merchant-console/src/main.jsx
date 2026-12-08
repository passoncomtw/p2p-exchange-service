import 'src/i18n'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Provider } from 'react-redux'
import { PersistGate } from 'redux-persist/integration/react'
import { BrowserRouter } from 'react-router'
import { ThemeProvider } from '@mui/material/styles'
import CssBaseline from '@mui/material/CssBaseline'
import theme from 'src/theme'
import server from 'src/apis/index'
import store, { persistor } from 'src/store/index'
import { signOut } from 'src/slices/authSlice'
import App from './App.jsx'
import './index.css'

// 登入逾期時回到登入頁
server.interceptors.response.use(undefined, (error) => {
  if (error.response?.status === 401 && store.getState().auth.isAuth) store.dispatch(signOut())
  return Promise.reject(error)
})

createRoot(document.getElementById('root')).render(
  <StrictMode>
    <Provider store={store}>
      <PersistGate loading={null} persistor={persistor}>
        <ThemeProvider theme={theme}>
          <CssBaseline />
          <BrowserRouter>
            <App />
          </BrowserRouter>
        </ThemeProvider>
      </PersistGate>
    </Provider>
  </StrictMode>,
)
