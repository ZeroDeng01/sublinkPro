import { useCallback, useState, useEffect, useLayoutEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams, useLocation } from 'react-router-dom';

// material-ui
import Box from '@mui/material/Box';
import Button from '@mui/material/Button';
import Menu from '@mui/material/Menu';
import MenuItem from '@mui/material/MenuItem';
import Select from '@mui/material/Select';
import useMediaQuery from '@mui/material/useMediaQuery';
import Tab from '@mui/material/Tab';
import Tabs from '@mui/material/Tabs';
import Alert from '@mui/material/Alert';
import Snackbar from '@mui/material/Snackbar';

// icons
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import PersonIcon from '@mui/icons-material/Person';
import LanguageIcon from '@mui/icons-material/Language';
import TelegramIcon from '@mui/icons-material/Telegram';
import TuneIcon from '@mui/icons-material/Tune';
import FilterAltIcon from '@mui/icons-material/FilterAlt';
import StorageIcon from '@mui/icons-material/Storage';
import PsychologyIcon from '@mui/icons-material/Psychology';
import CloudQueueIcon from '@mui/icons-material/CloudQueue';
import ExtensionIcon from '@mui/icons-material/Extension';
import BackupIcon from '@mui/icons-material/Backup';

// project imports
import { getSettingsTab } from './settingsTab';
import MainCard from 'ui-component/cards/MainCard';
import ProfileSettings from './components/ProfileSettings';
import SubscriptionAddressSettings from './components/SubscriptionAddressSettings';
import TelegramSettings from './components/TelegramSettings';
import NodeDedupSettings from './components/NodeDedupSettings';
import GlobalNodeProcessingSettings from './components/GlobalNodeProcessingSettings';
import DatabaseMigrationSettings from './components/DatabaseMigrationSettings';
import AIAssistantSettings from './components/AIAssistantSettings';
import CloudflareTunnelSettings from './components/CloudflareTunnelSettings';
import SubStoreSettings from './components/SubStoreSettings';
import BackupSettings from './components/BackupSettings';
import { useAuth } from 'contexts/AuthContext';

// ==============================|| Tab Panel ||============================== //

function TabPanel({ children, value, index }) {
  return (
    <Box
      role="tabpanel"
      hidden={value !== index}
      id={`settings-tabpanel-${index}`}
      aria-labelledby={`settings-tab-${index}`}
      sx={{
        pt: 2,
        '& .MuiFormControlLabel-root:has(> .MuiSwitch-root)': {
          flexDirection: 'row-reverse',
          justifyContent: 'space-between',
          gap: 1,
          mx: 0
        }
      }}
    >
      {value === index && children}
    </Box>
  );
}

function a11yProps(index) {
  return {
    id: `settings-tab-${index}`,
    'aria-controls': `settings-tabpanel-${index}`
  };
}

// ==============================|| 应用设置 ||============================== //

const moreButtonWidth = 80;
const iconWidth = 28; // 20px 图标 + 8px 间距
const menuSlots = { backdrop: { sx: { bgcolor: 'transparent', backdropFilter: 'none' } } };

export default function UserSettings() {
  const { t } = useTranslation();
  const compact = useMediaQuery((theme) => theme.breakpoints.down('md'));
  const barRef = useRef(null);
  const listRef = useRef(null);
  const [showIcons, setShowIcons] = useState(false);
  const [firstHidden, setFirstHidden] = useState(Infinity);
  const [menuAnchor, setMenuAnchor] = useState(null);
  const [searchParams, setSearchParams] = useSearchParams();
  const location = useLocation();
  const { user } = useAuth();
  const isAdmin = [user?.role, ...(user?.roles || [])].some((role) => String(role || '').toLowerCase() === 'admin');
  const targetTab = getSettingsTab(searchParams.get('tab') || location.state?.targetTab, isAdmin);
  const [tabValue, setTabValue] = useState(targetTab ?? 0);
  const [loading, setLoading] = useState(false);
  const [snackbar, setSnackbar] = useState({ open: false, message: '', severity: 'success' });

  // 同一设置页内也可以从顶栏再次跳转到指定页签。
  useEffect(() => {
    if (targetTab !== undefined) setTabValue(targetTab);
  }, [location.key, targetTab]);

  useEffect(() => {
    if (searchParams.has('tab')) {
      const next = new URLSearchParams(searchParams);
      next.delete('tab');
      setSearchParams(next, { replace: true });
    }
  }, [searchParams, setSearchParams]);

  const selectTab = (value) => {
    setTabValue(value);
    setMenuAnchor(null);
  };

  const showMessage = useCallback((message, severity = 'success') => {
    setSnackbar({ open: true, message, severity });
  }, []);

  const handleSnackbarClose = useCallback(() => {
    setSnackbar((prev) => ({ ...prev, open: false }));
  }, []);

  const tabs = [
    { value: 0, label: t('settings.tabs.profile'), icon: <PersonIcon /> },
    { value: 1, label: t('settings.tabs.subscriptionAddress'), icon: <LanguageIcon /> },
    { value: 3, label: t('settings.tabs.nodeDedup'), icon: <TuneIcon /> },
    { value: 4, label: t('settings.tabs.globalNodeProcessing'), icon: <FilterAltIcon /> },
    { value: 2, label: t('settings.tabs.telegram'), icon: <TelegramIcon /> },
    { value: 5, label: t('settings.tabs.aiAssistant'), icon: <PsychologyIcon /> },
    { value: 6, label: 'Cloudflare Tunnel', icon: <CloudQueueIcon /> },
    { value: 7, label: t('settings.tabs.subStore'), icon: <ExtensionIcon /> },
    { value: 8, label: t('settings.tabs.backup'), icon: <BackupIcon />, disabled: !isAdmin },
    { value: 9, label: t('settings.tabs.dataMigration'), icon: <StorageIcon /> }
  ];

  const activeIndex = tabs.findIndex((tab) => tab.value === tabValue);
  const inMenu = (index) => index >= firstHidden && index !== activeIndex;

  // 空间不足时先隐藏图标，再从末尾收起标签，始终保留当前项。
  useLayoutEffect(() => {
    if (compact) {
      setMenuAnchor(null);
      return;
    }
    const bar = barRef.current;
    const items = Array.from(listRef.current.children);
    const measure = () => {
      const widths = items.map((item) => item.getBoundingClientRect().width - (showIcons ? iconWidth : 0));
      let width = widths.reduce((sum, item) => sum + item, 0);
      let count = widths.length;
      setShowIcons(width + count * iconWidth <= bar.clientWidth);
      if (width > bar.clientWidth) {
        while (count && width + moreButtonWidth > bar.clientWidth) {
          count--;
          if (count !== activeIndex) width -= widths[count];
        }
      }
      setFirstHidden(count);
      if (count === items.length) setMenuAnchor(null);
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(bar);
    items.forEach((item) => observer.observe(item));
    return () => observer.disconnect();
  }, [compact, activeIndex, showIcons]);

  return (
    <MainCard title={t('navigation.items.appSettings')}>
      {compact ? (
        <Select
          id={`settings-tab-${tabValue}`}
          fullWidth
          size="small"
          value={tabValue}
          onChange={(event) => selectTab(event.target.value)}
          MenuProps={{ slotProps: menuSlots }}
          inputProps={{ 'aria-label': t('navigation.items.appSettings') }}
          sx={{ '& .MuiSelect-select': { display: 'flex', alignItems: 'center', gap: 1.5, minHeight: 28 } }}
        >
          {tabs.map(({ value, label, icon, disabled }) => (
            <MenuItem key={value} value={value} disabled={disabled} sx={{ gap: 1.5 }}>
              {icon}
              {label}
            </MenuItem>
          ))}
        </Select>
      ) : (
        <Box ref={barRef} sx={{ display: 'flex', alignItems: 'center', borderBottom: 1, borderColor: 'divider' }}>
          <Tabs
            value={tabValue}
            onChange={(_, value) => selectTab(value)}
            aria-label={t('navigation.items.appSettings')}
            slotProps={{ list: { ref: listRef } }}
            sx={{
              flex: 1,
              minWidth: 0,
              '& .MuiTabs-list': { borderBottom: 0 },
              '& .MuiTab-root': { minWidth: 0, width: 'max-content', minHeight: 48, px: 1.5, textTransform: 'none', whiteSpace: 'nowrap' },
              '& .MuiTab-icon': { fontSize: 20 }
            }}
          >
            {tabs.map(({ value, label, icon, disabled }, index) => (
              <Tab
                key={value}
                {...a11yProps(value)}
                value={value}
                label={label}
                icon={showIcons ? icon : undefined}
                iconPosition="start"
                disabled={disabled || inMenu(index)}
                sx={inMenu(index) && { position: 'absolute', left: 0, visibility: 'hidden' }}
              />
            ))}
          </Tabs>
          {firstHidden < tabs.length && (
            <Button
              sx={{ width: moreButtonWidth, whiteSpace: 'nowrap' }}
              endIcon={<ExpandMoreIcon />}
              aria-haspopup="menu"
              aria-expanded={Boolean(menuAnchor)}
              onClick={(event) => setMenuAnchor(event.currentTarget)}
            >
              {t('common.more')}
            </Button>
          )}
          <Menu slotProps={menuSlots} anchorEl={menuAnchor} open={Boolean(menuAnchor)} onClose={() => setMenuAnchor(null)}>
            {tabs
              .filter((_, index) => inMenu(index))
              .map(({ value, label, icon, disabled }) => (
                <MenuItem key={value} disabled={disabled} onClick={() => selectTab(value)} sx={{ gap: 1.5 }}>
                  {icon}
                  {label}
                </MenuItem>
              ))}
          </Menu>
        </Box>
      )}

      <TabPanel value={tabValue} index={0}>
        <ProfileSettings showMessage={showMessage} loading={loading} setLoading={setLoading} />
      </TabPanel>

      <TabPanel value={tabValue} index={1}>
        <SubscriptionAddressSettings showMessage={showMessage} />
      </TabPanel>

      <TabPanel value={tabValue} index={2}>
        <TelegramSettings showMessage={showMessage} loading={loading} setLoading={setLoading} />
      </TabPanel>

      <TabPanel value={tabValue} index={3}>
        <NodeDedupSettings showMessage={showMessage} />
      </TabPanel>

      <TabPanel value={tabValue} index={4}>
        <GlobalNodeProcessingSettings showMessage={showMessage} />
      </TabPanel>

      <TabPanel value={tabValue} index={5}>
        <AIAssistantSettings showMessage={showMessage} loading={loading} setLoading={setLoading} />
      </TabPanel>

      <TabPanel value={tabValue} index={6}>
        <CloudflareTunnelSettings showMessage={showMessage} />
      </TabPanel>

      <TabPanel value={tabValue} index={7}>
        <SubStoreSettings showMessage={showMessage} />
      </TabPanel>

      <TabPanel value={tabValue} index={8}>
        {isAdmin && <BackupSettings showMessage={showMessage} />}
      </TabPanel>

      <TabPanel value={tabValue} index={9}>
        <DatabaseMigrationSettings showMessage={showMessage} />
      </TabPanel>

      {/* 提示消息 */}
      <Snackbar
        open={snackbar.open}
        autoHideDuration={3000}
        onClose={handleSnackbarClose}
        anchorOrigin={{ vertical: 'top', horizontal: 'center' }}
      >
        <Alert severity={snackbar.severity}>{snackbar.message}</Alert>
      </Snackbar>
    </MainCard>
  );
}
