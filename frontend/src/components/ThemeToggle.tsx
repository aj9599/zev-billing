import { Moon, Sun } from 'lucide-react';
import { toggleTheme, useTheme } from '../theme/theme';
import { useTranslation } from '../i18n';

interface Props {
  /** Drawn on the petrol sidebar instead of a light surface. */
  onDark?: boolean;
  size?: number;
}

export default function ThemeToggle({ onDark, size = 36 }: Props) {
  const theme = useTheme();
  const { t } = useTranslation();
  const label = theme === 'dark' ? t('theme.toLight') : t('theme.toDark');
  return (
    <button
      type="button"
      onClick={toggleTheme}
      aria-label={label}
      title={label}
      className={onDark ? 'theme-toggle theme-toggle-ondark' : 'theme-toggle'}
      style={{ width: size, height: size, minHeight: size }}
    >
      {theme === 'dark' ? <Sun size={18} /> : <Moon size={18} />}
    </button>
  );
}
