import { Link as RouterLink } from 'react-router-dom';
import { useTranslation } from 'react-i18next';

// material-ui
import Link from '@mui/material/Link';
import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';

// project imports
import TelegramCommunityLink from 'components/TelegramCommunityLink';
import useConfig from 'hooks/useConfig';

export default function Footer() {
  const { t } = useTranslation();
  const { version } = useConfig();

  return (
    <Stack direction="row" sx={{ alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 1, pt: 3, mt: 'auto' }}>
      <Typography variant="caption" sx={{ minWidth: 0, overflowWrap: 'anywhere' }}>
        &copy;{' '}
        <Typography
          component={RouterLink}
          variant="inherit"
          to="https://github.com/ZeroDeng01/sublinkPro"
          target="_blank"
          sx={{ textDecoration: 'none', color: 'primary.main' }}
        >
          SublinkPro {version || 'dev'}
        </Typography>
      </Typography>
      <Stack direction="row" sx={{ gap: 1.5, alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap' }}>
        <Link
          component={RouterLink}
          to="https://github.com/ZeroDeng01/sublinkPro"
          underline="hover"
          target="_blank"
          variant="caption"
          color="text.primary"
        >
          GitHub
        </Link>
        <Link
          component={RouterLink}
          to="https://github.com/ZeroDeng01/sublinkPro/blob/main/LICENSE"
          underline="hover"
          target="_blank"
          variant="caption"
          color="text.primary"
        >
          {t('footer.license')}
        </Link>
        <Link
          component={RouterLink}
          to="https://github.com/ZeroDeng01/sublinkPro/issues"
          underline="hover"
          target="_blank"
          variant="caption"
          color="text.primary"
        >
          {t('footer.feedback')}
        </Link>
        <TelegramCommunityLink />
      </Stack>
    </Stack>
  );
}
