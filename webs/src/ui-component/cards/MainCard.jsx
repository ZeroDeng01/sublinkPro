import PropTypes from 'prop-types';

// material-ui
import Card from '@mui/material/Card';
import CardContent from '@mui/material/CardContent';
import CardHeader from '@mui/material/CardHeader';
import Divider from '@mui/material/Divider';
import Typography from '@mui/material/Typography';
import { alpha } from '@mui/material/styles';

import useResolvedColorScheme from 'hooks/useResolvedColorScheme';

// constant
const headerStyle = {
  flexWrap: 'wrap',
  gap: 1,
  '& .MuiCardHeader-content': { minWidth: 'min-content' },
  '& .MuiCardHeader-action': {
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'flex-end',
    flexWrap: 'wrap',
    gap: 1,
    alignSelf: 'center',
    m: 0,
    ml: 'auto',
    maxWidth: '100%',
    '@media (pointer: coarse)': {
      '& .MuiButton-root': { minHeight: 44 },
      '& .MuiIconButton-root': { minWidth: 44, minHeight: 44 }
    }
  }
};

export default function MainCard({
  border = false,
  boxShadow,
  children,
  content = true,
  contentClass = '',
  contentSX = {},
  headerSX = {},
  darkTitle,
  secondary,
  shadow,
  sx = {},
  title,
  ref,
  ...others
}) {
  const defaultShadow = '0 2px 14px 0 rgb(32 40 45 / 8%)';
  const { isDark } = useResolvedColorScheme();
  const pagePanel = Boolean(title) && !border;

  return (
    <Card
      ref={ref}
      {...others}
      sx={(theme) => {
        const pagePanelShadow = isDark
          ? `0 18px 42px ${alpha(theme.palette.common.black, 0.22)}, inset 0 1px 0 ${alpha(theme.palette.common.white, 0.035)}`
          : `0 14px 34px ${alpha(theme.palette.primary.dark, 0.055)}, 0 3px 10px ${alpha(theme.palette.grey[500], 0.075)}`;

        return {
          border: border || pagePanel ? '1px solid' : 'none',
          borderColor: pagePanel ? (isDark ? alpha(theme.palette.common.white, 0.08) : alpha(theme.palette.primary.main, 0.1)) : 'divider',
          borderRadius: pagePanel ? 3 : undefined,
          bgcolor: pagePanel ? 'background.paper' : undefined,
          boxShadow: pagePanel ? pagePanelShadow : undefined,
          overflow: pagePanel ? 'hidden' : undefined,
          ':hover': {
            boxShadow: boxShadow ? shadow || defaultShadow : pagePanel ? pagePanelShadow : 'inherit'
          },
          ...(typeof sx === 'function' ? sx(theme) : sx || {})
        };
      }}
    >
      {title && (
        <>
          <CardHeader
            sx={{ ...(pagePanel && { px: { xs: 2, sm: 3 }, py: { xs: 2, sm: 2.5 } }), ...headerStyle, ...headerSX }}
            title={darkTitle ? <Typography variant="h3">{title}</Typography> : title}
            action={secondary}
          />
          <Divider />
        </>
      )}
      {content && (
        <CardContent
          sx={{ ...(pagePanel && { p: { xs: 2, sm: 3 }, '&:last-child': { pb: { xs: 2, sm: 3 } } }), ...contentSX }}
          className={contentClass}
        >
          {children}
        </CardContent>
      )}
      {!content && children}
    </Card>
  );
}

MainCard.propTypes = {
  border: PropTypes.bool,
  boxShadow: PropTypes.bool,
  children: PropTypes.oneOfType([PropTypes.string, PropTypes.node]),
  content: PropTypes.bool,
  contentClass: PropTypes.string,
  contentSX: PropTypes.object,
  headerSX: PropTypes.object,
  darkTitle: PropTypes.bool,
  secondary: PropTypes.any,
  shadow: PropTypes.string,
  sx: PropTypes.oneOfType([PropTypes.object, PropTypes.func]),
  title: PropTypes.oneOfType([PropTypes.string, PropTypes.node]),
  ref: PropTypes.object,
  others: PropTypes.any
};
