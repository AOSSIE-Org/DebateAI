import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ThemeToggle } from '../ThemeToggle';
import { ThemeContext, ThemeOptions } from '../../context/theme-provider';

function renderWithTheme(theme: ThemeOptions, toggleTheme = vi.fn()) {
  render(
    <ThemeContext.Provider value={{ theme, toggleTheme }}>
      <ThemeToggle />
    </ThemeContext.Provider>
  );
  return toggleTheme;
}

describe('ThemeToggle', () => {
  it('renders an accessible icon-only button', () => {
    renderWithTheme(ThemeOptions.Dark);
    const button = screen.getByRole('button', { name: 'Toggle Theme' });

    expect(button.textContent).toBe('');
  });

  it('calls toggleTheme when clicked', async () => {
    const toggleTheme = renderWithTheme(ThemeOptions.Light);
    await userEvent.click(screen.getByRole('button', { name: 'Toggle Theme' }));

    expect(toggleTheme).toHaveBeenCalledTimes(1);
  });
});
