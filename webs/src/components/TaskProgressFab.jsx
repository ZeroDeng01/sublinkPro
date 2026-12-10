import { useMemo, useState, useEffect, useRef, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { useTheme, alpha, keyframes } from '@mui/material/styles';
import Box from '@mui/material/Box';
import Fab from '@mui/material/Fab';
import Card from '@mui/material/Card';
import CardContent from '@mui/material/CardContent';
import Typography from '@mui/material/Typography';
import LinearProgress from '@mui/material/LinearProgress';
import Chip from '@mui/material/Chip';
import Fade from '@mui/material/Fade';
import Grow from '@mui/material/Grow';
import ClickAwayListener from '@mui/material/ClickAwayListener';
import SpeedIcon from '@mui/icons-material/Speed';
import CloudSyncIcon from '@mui/icons-material/CloudSync';
import LocalOfferIcon from '@mui/icons-material/LocalOffer';
import StorageIcon from '@mui/icons-material/Storage';
import BackupIcon from '@mui/icons-material/Backup';
import CheckCircleIcon from '@mui/icons-material/CheckCircle';
import ErrorIcon from '@mui/icons-material/Error';
import AccessTimeIcon from '@mui/icons-material/AccessTime';
import CloseIcon from '@mui/icons-material/Close';
import { useTaskProgress } from 'contexts/TaskProgressContext';
import useResolvedColorScheme from 'hooks/useResolvedColorScheme';
import {
  getTaskActionButtonSx,
  getTaskCardSx,
  getTaskCenterTokens,
  getTaskChipSx,
  getTaskDialogPaperSx,
  getTaskIconBoxSx,
  getTaskProgressSx,
  getTaskTypeMeta,
  TASK_CLUSTER_ACCENT
} from 'components/taskCenterTheme';

// ==============================|| CONSTANTS ||============================== //

const STORAGE_KEY = 'task_progress_fab_position';
const DEFAULT_POSITION = { right: 24, bottom: 24 };
const DRAG_THRESHOLD = 5; // pixels to distinguish click from drag
const FAB_SIZE = 56;
const MOBILE_FAB_SIZE = 52;

// ==============================|| ANIMATIONS ||============================== //

const spin = keyframes`
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
`;

const pulse = keyframes`
  0%, 100% {
    opacity: 1;
    transform: scale(1);
  }
  50% {
    opacity: 0.8;
    transform: scale(0.95);
  }
`;

const slideIn = keyframes`
  from {
    opacity: 0;
    transform: translateY(-10px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
`;

const glowPulse = keyframes`
  0%, 100% {
    box-shadow: 0 0 0 3px var(--glow-color, rgba(33, 150, 243, 0.2));
  }
  50% {
    box-shadow: 0 0 0 6px var(--glow-color, rgba(33, 150, 243, 0.28));
  }
`;

// ==============================|| TIME FORMATTING HELPER ||============================== //

const formatTime = (ms, t) => {
  if (ms < 0) return '--';
  const seconds = Math.floor(ms / 1000);
  if (seconds < 60) return t('tasks.time.seconds', { count: seconds });
  const minutes = Math.floor(seconds / 60);
  const secs = seconds % 60;
  if (minutes < 60) return t('tasks.time.minutesSeconds', { minutes, seconds: secs });
  const hours = Math.floor(minutes / 60);
  const mins = minutes % 60;
  return t('tasks.time.hoursMinutes', { hours, minutes: mins });
};

// ==============================|| POSITION STORAGE HELPERS ||============================== //

const loadPosition = () => {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved) {
      const pos = JSON.parse(saved);
      if (typeof pos.right === 'number' && typeof pos.bottom === 'number') {
        return pos;
      }
    }
  } catch {
    // ignore
  }
  return DEFAULT_POSITION;
};

const savePosition = (position) => {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(position));
  } catch {
    // ignore
  }
};

// ==============================|| FAB TASK ITEM ||============================== //

const FabTaskItem = ({ task, currentTime, theme, tokens }) => {
  const { t } = useTranslation();
  const progress = useMemo(() => {
    if (!task.total || task.total === 0) return 0;
    return Math.round((task.current / task.total) * 100);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [task.current, task.total]);

  const taskConfig = useMemo(() => {
    const meta = getTaskTypeMeta(task.taskType, t);
    const iconMap = {
      speed_test: SpeedIcon,
      sub_update: CloudSyncIcon,
      tag_rule: LocalOfferIcon,
      db_migration: StorageIcon,
      webdav_backup: BackupIcon,
      local_backup: BackupIcon,
      s3_backup: BackupIcon
    };

    return {
      icon: iconMap[task.taskType] || CloudSyncIcon,
      label: meta.label,
      accentColor: meta.color
    };
  }, [task.taskType, t]);

  const Icon = taskConfig.icon;
  const isCompleted = task.status === 'completed';
  const isError = task.status === 'error';

  const timeInfo = useMemo(() => {
    if (!task.startTime || isCompleted || isError) return null;

    const elapsed = currentTime - task.startTime;
    const progressRatio = task.total > 0 ? task.current / task.total : 0;
    const elapsedStr = formatTime(elapsed, t);

    let remainingStr = null;
    if (progressRatio > 0.05 && progressRatio < 1) {
      const remaining = (elapsed / progressRatio) * (1 - progressRatio);
      remainingStr = formatTime(remaining, t);
    }

    return { elapsedStr, remainingStr };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [task.startTime, task.current, task.total, currentTime, isCompleted, isError, t]);

  const resultDisplay = useMemo(() => {
    if (!task.result) return null;

    if (task.taskType === 'speed_test' && task.result.speed !== undefined) {
      const speed = task.result.speed;
      const latency = task.result.latency;
      if (speed === -1) return t('tasks.result.speedTestFailed');
      if (speed === 0) return latency > 0 ? t('tasks.result.latency', { latency }) : null;
      return `${speed.toFixed(2)} MB/s | ${latency}ms`;
    }

    if (task.taskType === 'sub_update') {
      const { added, exists, deleted } = task.result;
      const parts = [];
      if (added !== undefined) parts.push(t('tasks.result.added', { count: added }));
      if (exists !== undefined) parts.push(t('tasks.result.exists', { count: exists }));
      if (deleted !== undefined) parts.push(t('tasks.result.deleted', { count: deleted }));
      return parts.length > 0 ? parts.join(' · ') : null;
    }

    if (task.taskType === 'tag_rule') {
      const { matchedCount, totalCount } = task.result;
      if (matchedCount !== undefined && totalCount !== undefined) {
        return t('tasks.result.matchedNodes', { matched: matchedCount, total: totalCount });
      }
    }

    if (task.taskType === 'db_migration') {
      const imported = task.result.imported || {};
      const importedKinds = Object.values(imported).filter((count) => Number(count) > 0).length;
      const warnings = task.result.warnings?.length || 0;
      if (importedKinds > 0) {
        return warnings > 0
          ? `${t('tasks.result.importedKinds', { count: importedKinds })} · ${t('tasks.result.warnings', { count: warnings })}`
          : t('tasks.result.importedKinds', { count: importedKinds });
      }
      if (warnings > 0) return t('tasks.result.warnings', { count: warnings });
    }

    return null;
  }, [task.result, task.taskType, t]);

  return (
    <Box
      sx={{
        animation: `${slideIn} 0.3s ease-out`,
        mb: 1.5,
        '&:last-child': { mb: 0 }
      }}
    >
      <Card
        sx={{
          ...getTaskCardSx(theme, tokens, taskConfig.accentColor, { compact: true }),
          borderRadius: 2.5,
          overflow: 'hidden',
          position: 'relative'
        }}
      >
        {!isCompleted && !isError && (
          <LinearProgress variant="determinate" value={progress} sx={getTaskProgressSx(tokens, taskConfig.accentColor, { height: 2 })} />
        )}

        <CardContent sx={{ py: 1.5, px: 2, '&:last-child': { pb: 1.5 } }}>
          <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 1.5 }}>
            <Box
              sx={{
                ...getTaskIconBoxSx(
                  theme,
                  tokens,
                  isCompleted ? theme.palette.success.main : isError ? theme.palette.error.main : taskConfig.accentColor,
                  {
                    size: 32,
                    radius: 1.5,
                    filled: isCompleted || isError
                  }
                ),
                flexShrink: 0,
                animation: !isCompleted && !isError ? `${pulse} 2s ease-in-out infinite` : 'none'
              }}
            >
              {isCompleted ? (
                <CheckCircleIcon sx={{ color: 'inherit', fontSize: 18 }} />
              ) : isError ? (
                <ErrorIcon sx={{ color: 'inherit', fontSize: 18 }} />
              ) : (
                <Icon sx={{ color: 'inherit', fontSize: 18 }} />
              )}
            </Box>

            <Box sx={{ flex: 1, minWidth: 0, overflow: 'hidden' }}>
              <Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', gap: 0.5, mb: 0.25 }}>
                <Box
                  sx={{
                    display: 'flex',
                    alignItems: 'center',
                    flexWrap: 'wrap',
                    gap: 0.5,
                    minWidth: 0,
                    flex: 1,
                    rowGap: 0.25
                  }}
                >
                  <Typography
                    variant="body2"
                    sx={{
                      fontWeight: 600,
                      fontSize: '0.8rem',
                      color: tokens.primaryText,
                      whiteSpace: 'nowrap',
                      flexShrink: 0
                    }}
                  >
                    {taskConfig.label}
                  </Typography>
                  {task.taskName && (
                    <Chip
                      label={task.taskName}
                      size="small"
                      sx={{
                        height: 16,
                        fontSize: '0.6rem',
                        fontWeight: 500,
                        ...getTaskChipSx(theme, tokens, taskConfig.accentColor),
                        '& .MuiChip-label': { px: 0.5, overflow: 'hidden', textOverflow: 'ellipsis' },
                        maxWidth: 70
                      }}
                    />
                  )}
                </Box>
                <Typography
                  variant="caption"
                  sx={{
                    fontWeight: 600,
                    fontSize: '0.75rem',
                    color: isCompleted ? theme.palette.success.main : isError ? theme.palette.error.main : taskConfig.accentColor,
                    whiteSpace: 'nowrap'
                  }}
                >
                  {isCompleted ? t('tasks.shortStatus.completed') : isError ? t('tasks.shortStatus.error') : `${progress}%`}
                </Typography>
              </Box>

              {task.currentItem && !isCompleted && (
                <Typography
                  variant="caption"
                  sx={{
                    color: tokens.secondaryText,
                    fontSize: '0.7rem',
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                    display: 'block',
                    mb: 0.25
                  }}
                >
                  {t('tasks.processingItem', { item: task.currentItem })}
                </Typography>
              )}

              <Box
                sx={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  flexWrap: 'wrap',
                  gap: 0.5
                }}
              >
                <Box sx={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 0.75 }}>
                  <Typography
                    variant="caption"
                    sx={{
                      color: tokens.secondaryText,
                      fontSize: '0.7rem'
                    }}
                  >
                    {task.current || 0} / {task.total || 0}
                  </Typography>

                  {timeInfo && (
                    <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                      <Typography
                        variant="caption"
                        sx={{
                          color: tokens.secondaryText,
                          fontSize: '0.65rem',
                          display: 'flex',
                          alignItems: 'center',
                          gap: 0.3
                        }}
                      >
                        <AccessTimeIcon sx={{ fontSize: 10 }} />
                        {timeInfo.elapsedStr}
                      </Typography>
                      {timeInfo.remainingStr && (
                        <Typography
                          variant="caption"
                          sx={{
                            color: tokens.secondaryText,
                            fontSize: '0.65rem'
                          }}
                        >
                          {t('tasks.remainingApprox', { time: timeInfo.remainingStr })}
                        </Typography>
                      )}
                    </Box>
                  )}
                </Box>

                {resultDisplay && (
                  <Typography
                    variant="caption"
                    sx={{
                      color: tokens.secondaryText,
                      fontSize: '0.7rem',
                      fontWeight: 500
                    }}
                  >
                    {resultDisplay}
                  </Typography>
                )}
              </Box>
            </Box>
          </Box>
        </CardContent>
      </Card>
    </Box>
  );
};

// ==============================|| TASK PROGRESS FAB ||============================== //

const TaskProgressFab = () => {
  const { t } = useTranslation();
  const theme = useTheme();
  const { isDark } = useResolvedColorScheme();
  const tokens = getTaskCenterTokens(theme, isDark);
  const { taskList, hasActiveTasks } = useTaskProgress();
  const [isExpanded, setIsExpanded] = useState(false);
  const [currentTime, setCurrentTime] = useState(Date.now());
  const [position, setPosition] = useState(loadPosition);

  // Drag state refs
  const fabRef = useRef(null);
  const isDragging = useRef(false);
  const hasMoved = useRef(false);
  const startPos = useRef({ x: 0, y: 0 });
  const startRight = useRef(0);
  const startBottom = useRef(0);

  // Update currentTime every second when there are active tasks
  useEffect(() => {
    if (!hasActiveTasks) return;
    const timer = setInterval(() => setCurrentTime(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [hasActiveTasks]);

  // Close panel when no tasks
  useEffect(() => {
    if (!hasActiveTasks) {
      setIsExpanded(false);
    }
  }, [hasActiveTasks]);

  // Calculate overall progress for the FAB icon
  const overallProgress = useMemo(() => {
    if (taskList.length === 0) return 0;
    const totalProgress = taskList.reduce((sum, task) => {
      if (!task.total || task.total === 0) return sum;
      return sum + (task.current / task.total) * 100;
    }, 0);
    return Math.round(totalProgress / taskList.length);
  }, [taskList]);

  // Check if any task is still running
  const hasRunningTask = useMemo(() => {
    return taskList.some((task) => task.status !== 'completed' && task.status !== 'error');
  }, [taskList]);

  // Get accent color based on task type
  const fabColor = useMemo(() => {
    if (!hasRunningTask) {
      return {
        main: theme.palette.success.main,
        glow: alpha(theme.palette.success.main, 0.22)
      };
    }
    // Check if any speed test is running
    const hasSpeedTest = taskList.some((task) => task.taskType === 'speed_test' && task.status !== 'completed' && task.status !== 'error');
    if (hasSpeedTest) {
      return {
        main: theme.palette.success.main,
        glow: alpha(theme.palette.success.main, 0.22)
      };
    }
    // Check if any tag rule is running
    const hasTagRule = taskList.some((task) => task.taskType === 'tag_rule' && task.status !== 'completed' && task.status !== 'error');
    if (hasTagRule) {
      return {
        main: theme.palette.warning.main,
        glow: alpha(theme.palette.warning.main, 0.22)
      };
    }
    const hasDbMigration = taskList.some(
      (task) => task.taskType === 'db_migration' && task.status !== 'completed' && task.status !== 'error'
    );
    if (hasDbMigration) {
      return {
        main: theme.palette.info.main,
        glow: alpha(theme.palette.info.main, 0.22)
      };
    }
    return {
      main: theme.palette.primary.main,
      glow: alpha(theme.palette.primary.main, 0.22)
    };
  }, [hasRunningTask, taskList, theme.palette]);

  const FabRunningIcon = useMemo(() => {
    if (taskList.some((task) => task.taskType === 'speed_test' && task.status !== 'completed' && task.status !== 'error')) {
      return SpeedIcon;
    }
    if (taskList.some((task) => task.taskType === 'tag_rule' && task.status !== 'completed' && task.status !== 'error')) {
      return LocalOfferIcon;
    }
    if (taskList.some((task) => task.taskType === 'db_migration' && task.status !== 'completed' && task.status !== 'error')) {
      return StorageIcon;
    }
    return CloudSyncIcon;
  }, [taskList]);

  // Drag handlers
  const handleDragStart = useCallback(
    (clientX, clientY) => {
      isDragging.current = true;
      hasMoved.current = false;
      startPos.current = { x: clientX, y: clientY };
      startRight.current = position.right;
      startBottom.current = position.bottom;
    },
    [position]
  );

  const handleDragMove = useCallback((clientX, clientY) => {
    if (!isDragging.current) return;

    const deltaX = startPos.current.x - clientX;
    const deltaY = startPos.current.y - clientY;

    // Check if moved enough to be considered a drag
    if (!hasMoved.current && (Math.abs(deltaX) > DRAG_THRESHOLD || Math.abs(deltaY) > DRAG_THRESHOLD)) {
      hasMoved.current = true;
    }

    if (hasMoved.current) {
      // Calculate new position with boundary constraints
      const isMobile = window.innerWidth < 600;
      const fabSize = isMobile ? MOBILE_FAB_SIZE : FAB_SIZE;
      const margin = isMobile ? 16 : 24;

      const maxRight = window.innerWidth - fabSize - margin;
      const maxBottom = window.innerHeight - fabSize - margin;

      const newRight = Math.max(margin, Math.min(maxRight, startRight.current + deltaX));
      const newBottom = Math.max(margin, Math.min(maxBottom, startBottom.current + deltaY));

      setPosition({ right: newRight, bottom: newBottom });
    }
  }, []);

  const handleDragEnd = useCallback(() => {
    if (isDragging.current && hasMoved.current) {
      // Save position to localStorage
      savePosition(position);
    }
    isDragging.current = false;
  }, [position]);

  // Mouse event handlers
  const handleMouseDown = useCallback(
    (e) => {
      e.preventDefault();
      handleDragStart(e.clientX, e.clientY);

      const handleMouseMove = (e) => handleDragMove(e.clientX, e.clientY);
      const handleMouseUp = () => {
        handleDragEnd();
        document.removeEventListener('mousemove', handleMouseMove);
        document.removeEventListener('mouseup', handleMouseUp);
      };

      document.addEventListener('mousemove', handleMouseMove);
      document.addEventListener('mouseup', handleMouseUp);
    },
    [handleDragStart, handleDragMove, handleDragEnd]
  );

  // Touch event handlers
  const handleTouchStart = useCallback(
    (e) => {
      const touch = e.touches[0];
      handleDragStart(touch.clientX, touch.clientY);
    },
    [handleDragStart]
  );

  const handleTouchMove = useCallback(
    (e) => {
      const touch = e.touches[0];
      handleDragMove(touch.clientX, touch.clientY);
    },
    [handleDragMove]
  );

  const handleTouchEnd = useCallback(() => {
    handleDragEnd();
  }, [handleDragEnd]);

  const handleFabClick = useCallback(() => {
    // Only toggle if not dragged
    if (!hasMoved.current) {
      setIsExpanded((prev) => !prev);
    }
    hasMoved.current = false;
  }, []);

  const handleClickAway = useCallback(() => {
    setIsExpanded(false);
  }, []);

  if (!hasActiveTasks) return null;

  const isMobile = typeof window !== 'undefined' && window.innerWidth < 600;
  const fabSize = isMobile ? MOBILE_FAB_SIZE : FAB_SIZE;
  const windowWidth = typeof window !== 'undefined' ? window.innerWidth : 1024;
  const windowHeight = typeof window !== 'undefined' ? window.innerHeight : 768;
  const safeGap = 16;
  const panelGap = 12;
  const panelWidth = Math.min(360, windowWidth - 32);
  const fabLeft = windowWidth - position.right - fabSize;
  const fabRight = fabLeft + fabSize;
  const fabTop = windowHeight - position.bottom - fabSize;
  const fabCenterX = fabLeft + fabSize / 2;
  const opensToRight = fabCenterX < windowWidth / 2;
  const desiredPanelLeft = opensToRight ? fabLeft : fabRight - panelWidth;
  const maxPanelLeft = windowWidth - panelWidth - safeGap;
  const panelLeft = Math.max(safeGap, Math.min(maxPanelLeft, desiredPanelLeft));
  const availableAbove = Math.max(0, fabTop - safeGap - panelGap);
  const availableBelow = Math.max(0, windowHeight - fabTop - fabSize - safeGap - panelGap);
  const opensAbove = availableAbove >= 220 || availableAbove >= availableBelow;
  const panelMaxHeight = Math.max(160, Math.min(isMobile ? windowHeight - 160 : 400, opensAbove ? availableAbove : availableBelow));
  const transformOriginX = Math.max(0, Math.min(panelWidth, fabCenterX - panelLeft));
  const transformOriginY = opensAbove ? 'bottom' : 'top';

  return (
    <ClickAwayListener onClickAway={handleClickAway}>
      <Box
        sx={{
          position: 'fixed',
          bottom: position.bottom,
          right: position.right,
          width: fabSize,
          height: fabSize,
          zIndex: theme.zIndex.tooltip,
          touchAction: 'none' // Prevent scroll on touch
        }}
      >
        {/* Expanded Card */}
        <Grow in={isExpanded} style={{ transformOrigin: `${transformOriginX}px ${transformOriginY}` }} timeout={300}>
          <Card
            sx={{
              ...getTaskDialogPaperSx(theme, tokens),
              position: 'fixed',
              left: panelLeft,
              ...(opensAbove ? { bottom: position.bottom + fabSize + panelGap } : { top: fabTop + fabSize + panelGap }),
              width: panelWidth,
              maxWidth: 'calc(100vw - 32px)',
              maxHeight: panelMaxHeight,
              overflow: 'hidden',
              borderRadius: 3,
              display: isExpanded ? 'block' : 'none'
            }}
          >
            <CardContent sx={{ p: 2 }}>
              {/* Header */}
              <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1.5 }}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                  <Box
                    sx={{
                      ...getTaskIconBoxSx(theme, tokens, TASK_CLUSTER_ACCENT, { size: 28, radius: 1.25 })
                    }}
                  >
                    <Typography sx={{ fontSize: '0.85rem', color: 'inherit' }}>⏳</Typography>
                  </Box>
                  <Typography variant="subtitle2" sx={{ fontWeight: 600, fontSize: '0.9rem', color: tokens.primaryText }}>
                    {t('tasks.progressTitle')}
                  </Typography>
                  <Chip
                    label={t('tasks.taskCount', { count: taskList.length })}
                    size="small"
                    sx={{
                      height: 20,
                      fontSize: '0.65rem',
                      fontWeight: 500,
                      ...getTaskChipSx(theme, tokens, TASK_CLUSTER_ACCENT)
                    }}
                  />
                </Box>
                <Box
                  onClick={() => setIsExpanded(false)}
                  sx={{
                    ...getTaskActionButtonSx(theme, tokens, theme.palette.text.secondary),
                    width: 24,
                    height: 24,
                    borderRadius: 1,
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    cursor: 'pointer',
                    minWidth: 0,
                    p: 0
                  }}
                >
                  <CloseIcon sx={{ fontSize: 16, color: tokens.secondaryText }} />
                </Box>
              </Box>

              {/* Task list */}
              <Box sx={{ maxHeight: { xs: 'calc(100vh - 240px)', sm: 320 }, overflowY: 'auto', pr: 0.5 }}>
                {taskList.map((task) => (
                  <FabTaskItem key={task.taskId} task={task} currentTime={currentTime} theme={theme} tokens={tokens} />
                ))}
              </Box>
            </CardContent>
          </Card>
        </Grow>

        {/* FAB Button */}
        <Fade in={hasActiveTasks} timeout={300}>
          <Fab
            ref={fabRef}
            color="primary"
            onMouseDown={handleMouseDown}
            onTouchStart={handleTouchStart}
            onTouchMove={handleTouchMove}
            onTouchEnd={handleTouchEnd}
            onClick={handleFabClick}
            sx={{
              '--glow-color': fabColor.glow,
              width: fabSize,
              height: fabSize,
              bgcolor: tokens.floatingSurface,
              backgroundImage: `linear-gradient(180deg, ${alpha(fabColor.main, tokens.isDark ? 0.18 : 0.06)} 0%, ${tokens.floatingSurface} 100%)`,
              color: fabColor.main,
              border: '1px solid',
              borderColor: alpha(fabColor.main, tokens.isDark ? 0.28 : 0.24),
              boxShadow: tokens.isDark ? `0 18px 32px ${alpha(theme.palette.common.black, 0.28)}` : theme.shadows[6],
              transition: 'transform 0.2s ease, box-shadow 0.2s ease',
              animation: hasRunningTask ? `${glowPulse} 2s ease-in-out infinite` : 'none',
              cursor: isDragging.current ? 'grabbing' : 'grab',
              '&:hover': {
                transform: 'scale(1.05)',
                boxShadow: tokens.isDark ? `0 22px 38px ${alpha(theme.palette.common.black, 0.32)}` : theme.shadows[8],
                borderColor: alpha(fabColor.main, 0.36),
                bgcolor: tokens.floatingSurface
              },
              '&:active': {
                cursor: 'grabbing'
              }
            }}
          >
            {/* Inner content with spinning animation */}
            <Box
              sx={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                position: 'relative'
              }}
            >
              {/* Spinning ring for running tasks */}
              {hasRunningTask && (
                <Box
                  sx={{
                    position: 'absolute',
                    width: fabSize - 12,
                    height: fabSize - 12,
                    borderRadius: '50%',
                    border: '2px solid transparent',
                    borderTopColor: alpha(fabColor.main, 0.4),
                    animation: `${spin} 1.5s linear infinite`
                  }}
                />
              )}
              {/* Icon */}
              {hasRunningTask ? (
                <FabRunningIcon sx={{ fontSize: 26, color: 'inherit' }} />
              ) : (
                <CheckCircleIcon sx={{ fontSize: 26, color: 'success.main' }} />
              )}
            </Box>

            {/* Task count badge */}
            {taskList.length > 1 && (
              <Box
                sx={{
                  position: 'absolute',
                  top: -4,
                  right: -4,
                  minWidth: 20,
                  height: 20,
                  borderRadius: 10,
                  bgcolor: theme.palette.error.main,
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  px: 0.5,
                  boxShadow: `0 2px 8px ${alpha(theme.palette.error.main, 0.4)}`
                }}
              >
                <Typography sx={{ fontSize: '0.7rem', fontWeight: 600, color: '#fff' }}>{taskList.length}</Typography>
              </Box>
            )}

            {/* Progress ring */}
            {hasRunningTask && (
              <Box
                sx={{
                  position: 'absolute',
                  inset: -3,
                  borderRadius: '50%',
                  border: '2px solid transparent',
                  borderTopColor: alpha(fabColor.main, 0.32),
                  borderRightColor: overallProgress > 25 ? alpha(fabColor.main, 0.28) : 'transparent',
                  borderBottomColor: overallProgress > 50 ? alpha(fabColor.main, 0.24) : 'transparent',
                  borderLeftColor: overallProgress > 75 ? alpha(fabColor.main, 0.2) : 'transparent',
                  pointerEvents: 'none'
                }}
              />
            )}
          </Fab>
        </Fade>
      </Box>
    </ClickAwayListener>
  );
};

export default TaskProgressFab;
