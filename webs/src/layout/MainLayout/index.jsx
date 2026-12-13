import { useEffect } from 'react';
import { Outlet } from 'react-router-dom';

// material-ui
import { useTheme } from '@mui/material/styles';
import useMediaQuery from '@mui/material/useMediaQuery';
import AppBar from '@mui/material/AppBar';
import Toolbar from '@mui/material/Toolbar';
import Box from '@mui/material/Box';

// project imports
import Footer from './Footer';
import Header from './Header';
import Sidebar from './Sidebar';
import MainContentStyled from './MainContentStyled';
import StarGuideDialog from 'ui-component/StarGuideDialog';
import GeoIPWarningDialog from 'ui-component/GeoIPWarningDialog';
import TaskProgressFab from 'components/TaskProgressFab';

import Loader from 'ui-component/Loader';
import Breadcrumbs from 'ui-component/extended/Breadcrumbs';

import useConfig from 'hooks/useConfig';
import { handlerDrawerOpen, useGetMenuMaster } from 'api/menu';

// ==============================|| MAIN LAYOUT ||============================== //

export default function MainLayout() {
  const theme = useTheme();
  const downMD = useMediaQuery(theme.breakpoints.down('md'));

  const {
    state: { miniDrawer }
  } = useConfig();
  const { menuMasterLoading } = useGetMenuMaster();

  useEffect(() => {
    handlerDrawerOpen(!miniDrawer);
  }, [miniDrawer]);

  useEffect(() => {
    downMD && handlerDrawerOpen(false);
  }, [downMD]);

  // horizontal menu-list bar : drawer

  if (menuMasterLoading) return <Loader />;

  return (
    <Box sx={{ '--shell-header-height': { xs: '60px', md: '64px' } }}>
      {/* Star 引导弹窗 */}
      <StarGuideDialog />

      {/* GeoIP 缺失提示 */}
      <GeoIPWarningDialog />

      {/* header */}
      <AppBar
        enableColorOnDark
        position="sticky"
        color="inherit"
        elevation={0}
        sx={{ height: 'var(--shell-header-height)', bgcolor: 'background.paper' }}
      >
        <Toolbar
          disableGutters
          sx={{
            height: '100%',
            '&&': { minHeight: 0 },
            px: { xs: 1.5, md: 2 },
            '@media (pointer: coarse)': { '& button.MuiAvatar-root': { width: 'clamp(34px, 11vw, 44px)', height: 44 } },
            '& button:focus-visible': { outline: '2px solid', outlineColor: 'primary.main', outlineOffset: 2 }
          }}
        >
          <Header />
        </Toolbar>
      </AppBar>

      <Box sx={{ display: 'flex' }}>
        {/* menu / drawer */}
        <Sidebar />

        {/* main content */}
        <MainContentStyled>
          <Box sx={{ width: '100%', maxWidth: 1680, mx: 'auto', flex: 1, display: 'flex', flexDirection: 'column' }}>
            {/* breadcrumb */}
            {downMD && <Breadcrumbs card={false} title={false} icon={false} sx={{ mb: 1 }} />}
            <Outlet />
            <Footer />
          </Box>
        </MainContentStyled>
      </Box>

      {/* 任务进度悬浮按钮 */}
      <TaskProgressFab />
    </Box>
  );
}
