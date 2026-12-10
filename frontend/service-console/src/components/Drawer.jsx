import { Close as CloseIcon } from '@mui/icons-material'
import { DetailDrawer } from 'console-web/components/DetailDrawer'
import { InfoGrid } from 'console-web/components/InfoGrid'
import { radius } from 'src/theme/tokens'

const closeSx = { width: 44, height: 44, color: 'inherit' }

// 營運後台抽屜的標題字級與關閉鈕尺寸
export const Drawer = ({ titleSx, closeSx: closeOverride, closeIcon = <CloseIcon sx={{ fontSize: 20 }} />, ...props }) => (
  <DetailDrawer
    {...props}
    closeIcon={closeIcon}
    closeSx={{ ...closeSx, ...closeOverride }}
    titleSx={{ fontSize: 18, fontWeight: 600, ...titleSx }}
  />
)

// 詳情抽屜的兩欄資訊區塊
export const InfoPanel = ({ items }) => (
  <InfoGrid
    items={items}
    sx={{
      borderRadius: `${radius.lg - 2}px`,
      gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
      '& > div': { display: 'flex', flexDirection: 'column', gap: '2px' },
    }}
  />
)
