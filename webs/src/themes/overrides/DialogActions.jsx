// ==============================|| OVERRIDES - DIALOG ACTIONS ||============================== //

export default function DialogActions() {
  return {
    MuiDialogActions: {
      styleOverrides: {
        root: {
          padding: '16px 24px max(20px, env(safe-area-inset-bottom))',
          flexShrink: 0,
          flexWrap: 'wrap',
          gap: 8,
          '@media (pointer: coarse)': { '& .MuiButton-root': { minHeight: 44 } },
          '& > :not(:first-of-type)': {
            marginLeft: 0
          }
        }
      }
    }
  };
}
