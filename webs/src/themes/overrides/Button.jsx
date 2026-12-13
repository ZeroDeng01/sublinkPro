// ==============================|| OVERRIDES - BUTTON ||============================== //

export default function Button(theme) {
  return {
    MuiButton: {
      styleOverrides: {
        root: {
          minHeight: 36,
          '&.Mui-focusVisible': { outline: `3px solid ${theme.vars.palette.primary.main}`, outlineOffset: 3 }
        },
        sizeSmall: { minHeight: 32 },
        sizeLarge: { minHeight: 44 }
      }
    }
  };
}
