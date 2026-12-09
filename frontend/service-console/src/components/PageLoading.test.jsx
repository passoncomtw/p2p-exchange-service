import { lazy } from 'react'
import { render, screen } from '@testing-library/react'
import { ThemeProvider } from '@mui/material/styles'
import 'src/i18n'
import theme from 'src/theme'
import { PageLoading } from 'src/components/PageLoading'
import Loadable from 'src/components/Loadable'

const renderWithTheme = (ui) => render(<ThemeProvider theme={theme}>{ui}</ThemeProvider>)

describe('PageLoading', () => {
  it('shows an accessible loading indicator', () => {
    renderWithTheme(<PageLoading />)
    expect(screen.getByRole('status', { name: '載入中' })).toBeInTheDocument()
    expect(screen.getByRole('progressbar')).toBeInTheDocument()
  })

  it('fills the viewport in fullScreen mode and the content area otherwise', () => {
    const { rerender } = renderWithTheme(<PageLoading fullScreen />)
    const fullScreen = screen.getByRole('status')
    expect(fullScreen).toHaveAttribute('data-variant', 'fullScreen')
    expect(getComputedStyle(fullScreen).minHeight).toBe(`${window.innerHeight}px`) // 100vh

    rerender(<ThemeProvider theme={theme}><PageLoading /></ThemeProvider>)
    const content = screen.getByRole('status')
    expect(content).toHaveAttribute('data-variant', 'content')
    expect(getComputedStyle(content).minHeight).toBe('240px')
  })

  it('takes its color from the theme primary, not a hard-coded value', () => {
    renderWithTheme(<PageLoading />)
    const indicator = screen.getByRole('progressbar')
    expect(indicator.className).toMatch(/colorPrimary/)
    expect(getComputedStyle(indicator).color).toBe('rgb(28, 70, 200)') // theme.palette.primary.main (#1C46C8)
  })
})

describe('Loadable', () => {
  it('shows PageLoading while a lazy route is loading, then the route', async () => {
    let resolve
    const Lazy = lazy(() => new Promise((r) => { resolve = r }))
    const Routed = Loadable(Lazy)
    renderWithTheme(<Routed />)
    expect(screen.getByRole('status', { name: '載入中' })).toHaveAttribute('data-variant', 'content')

    resolve({ default: () => <div>route-ready</div> })
    expect(await screen.findByText('route-ready')).toBeInTheDocument()
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
  })
})
