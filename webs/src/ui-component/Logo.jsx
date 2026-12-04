import lightLogo from 'assets/images/logo.svg';
import darkLogo from 'assets/images/logo-dark.svg';
import useResolvedColorScheme from 'hooks/useResolvedColorScheme';

// ==============================|| LOGO ||============================== //

const Logo = () => {
  const { isDark } = useResolvedColorScheme();

  // WebKit can ignore the app's color scheme inside an external SVG.
  return <img src={isDark ? darkLogo : lightLogo} alt="SublinkPro" height={32} />;
};

export default Logo;
