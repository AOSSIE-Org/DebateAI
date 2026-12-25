import { useContext } from "react";
import { ThemeContext, ThemeOptions } from "../context/theme-provider";
import { Moon, Sun, Contrast } from "lucide-react";

interface ThemeToggleProps {
  iconSize?: number;
}

export function ThemeToggle({ iconSize = 20 }: ThemeToggleProps) {
  const { theme, toggleTheme } = useContext(ThemeContext);

  const icons = {
    [ThemeOptions.Light]: Sun,
    [ThemeOptions.Dark]: Moon,
    [ThemeOptions.Contrast]: Contrast,
  };

  const CurrentIcon = icons[theme];

  return (
    <button
      type="button"
      onClick={toggleTheme}
      className="p-2 rounded-full hover:bg-muted transition-all duration-300 hover:scale-110 active:scale-90"
      aria-label={`Current theme: ${theme}. Toggle theme`}
      title="Toggle Theme"
    >
      <CurrentIcon
        size={iconSize}
        className="transition-transform duration-500 hover:rotate-12"
      />
    </button>
  );
}
