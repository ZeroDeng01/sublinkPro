import { styled } from '@mui/material/styles';

const MainContentStyled = styled('main')(({ theme }) => ({
  display: 'flex',
  flexDirection: 'column',
  flex: '1 1 0',
  minWidth: 0,
  minHeight: 'calc(100dvh - var(--shell-header-height))',
  backgroundColor: theme.vars.palette.background.paper,
  padding: theme.spacing(3),
  [theme.breakpoints.down('md')]: { padding: theme.spacing(2) },
  [theme.breakpoints.down('sm')]: { padding: theme.spacing(1.5) }
}));

export default MainContentStyled;
