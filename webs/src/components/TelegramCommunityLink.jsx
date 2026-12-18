import Link from '@mui/material/Link';
import { useTranslation } from 'react-i18next';

export default function TelegramCommunityLink() {
  const { t } = useTranslation();

  return (
    <Link href="https://t.me/SublinkPro" target="_blank" rel="noopener noreferrer" underline="hover" variant="caption" color="text.primary">
      {t('footer.telegramCommunity')}
    </Link>
  );
}
