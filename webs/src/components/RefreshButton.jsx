import { useTranslation } from 'react-i18next';
import IconButton from '@mui/material/IconButton';
import RefreshIcon from '@mui/icons-material/Refresh';

export default function RefreshButton({ loading, disabled, onClick, label }) {
  const { t } = useTranslation();
  const title = label || t('common.refresh');

  return (
    <IconButton aria-label={title} title={title} disabled={loading || disabled} onClick={onClick}>
      <RefreshIcon
        sx={
          loading && {
            '@media (prefers-reduced-motion: no-preference)': { animation: 'refresh-spin 1s linear infinite' },
            '@keyframes refresh-spin': { to: { transform: 'rotate(360deg)' } }
          }
        }
      />
    </IconButton>
  );
}
