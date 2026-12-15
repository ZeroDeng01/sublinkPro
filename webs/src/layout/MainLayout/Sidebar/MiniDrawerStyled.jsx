import { styled } from '@mui/material/styles';
import Drawer from '@mui/material/Drawer';

import { drawerWidth } from 'store/constant';

const MiniDrawerStyled = styled(Drawer, { shouldForwardProp: (prop) => prop !== 'open' })(({ theme, open }) => ({
  width: open ? drawerWidth : 72,
  flexShrink: 0,
  whiteSpace: 'nowrap',
  '& .MuiDrawer-paper': {
    width: 'inherit',
    top: 'var(--shell-header-height)',
    height: 'calc(100% - var(--shell-header-height))',
    zIndex: 1099,
    overflowX: 'hidden',
    backgroundColor: theme.vars.palette.background.paper,
    borderRight: 0,
    boxShadow: 'none'
  }
}));

export default MiniDrawerStyled;
