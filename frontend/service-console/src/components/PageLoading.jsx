import { Box, CircularProgress } from '@mui/material'
import { useTranslation } from 'react-i18next'

const FULL_SCREEN_SX = { width: '100%', minHeight: '100vh' }
const CONTENT_AREA_SX = { width: '100%', minHeight: 240, height: '100%' }

// 整頁載入畫面。fullScreen 占滿整個視窗（應用程式啟動）；預設占滿所在的內容區，保留側邊欄與頂部導航。
// 顏色取自 theme 的主色，不寫死色碼。
export function PageLoading({ fullScreen = false }) {
  const { t } = useTranslation()
  return (
    <Box
      role="status"
      aria-label={t('common.loading')}
      data-variant={fullScreen ? 'fullScreen' : 'content'}
      sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', ...(fullScreen ? FULL_SCREEN_SX : CONTENT_AREA_SX) }}
    >
      <CircularProgress color="primary" />
    </Box>
  )
}
