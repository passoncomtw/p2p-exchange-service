import { render, screen } from '@testing-library/react'
import { ThemeProvider } from '@mui/material/styles'
import { PersistGate } from 'redux-persist/integration/react'
import 'src/i18n'
import theme from 'src/theme'
import { PageLoading } from 'src/components/PageLoading'
import PlatformWalletScreen from 'src/screens/PlatformWalletScreen'

vi.mock('src/apis', () => ({ default: { get: vi.fn(() => new Promise(() => {})) } }))

const wrap = (ui) => <ThemeProvider theme={theme}>{ui}</ThemeProvider>

describe('PageLoading 套用位置', () => {
  it('還原登入狀態期間（PersistGate 尚未完成）顯示全視窗 loading 而非空白', () => {
    const persistor = {
      subscribe: () => () => {},
      getState: () => ({ bootstrapped: false }),
      persist: () => {},
    }
    render(wrap(
      <PersistGate loading={<PageLoading fullScreen />} persistor={persistor}>
        <div>app-ready</div>
      </PersistGate>,
    ))
    expect(screen.getByRole('status', { name: '載入中' })).toHaveAttribute('data-variant', 'fullScreen')
    expect(screen.queryByText('app-ready')).not.toBeInTheDocument()
  })

  it('平台錢包頁資料載入時顯示內容區 loading', () => {
    render(wrap(<PlatformWalletScreen />))
    expect(screen.getByRole('status', { name: '載入中' })).toHaveAttribute('data-variant', 'content')
  })
})
