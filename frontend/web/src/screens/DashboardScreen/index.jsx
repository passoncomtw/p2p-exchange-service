import { useTranslation } from 'react-i18next'
import { Typography, Card, CardContent, Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const DashboardScreen = () => {
  const { t } = useTranslation()

  return (
    <Box>
      <Card sx={{ boxShadow: 'none', border: `1px solid ${tokens.borderDefault}` }}>
        <CardContent>
          <Typography sx={{ fontSize: '14px', color: tokens.textSecondary }}>
            {t('common.welcome')}
          </Typography>
        </CardContent>
      </Card>
    </Box>
  )
}

export default DashboardScreen
