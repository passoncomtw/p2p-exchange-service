import { Alert } from '@mui/material'

// 畫面含後端尚未提供的示意資料時顯示；示意資料只供顯示，不觸發任何真實寫入
export const MockNotice = ({ children }) => (
  <Alert severity="warning" role="note" sx={{ fontSize: 13 }}>
    {children}
  </Alert>
)
