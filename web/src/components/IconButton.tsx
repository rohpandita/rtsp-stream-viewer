import type { ButtonHTMLAttributes, ReactNode } from 'react';

interface Props extends ButtonHTMLAttributes<HTMLButtonElement> {
  label: string;
  shortcut?: string;
  children: ReactNode;
  active?: boolean;
}

/** Square icon button with an accessible label and a styled tooltip. */
export function IconButton({ label, shortcut, children, className, active, ...rest }: Props) {
  return (
    <button
      type="button"
      aria-label={label}
      aria-pressed={active}
      data-tip={shortcut ? `${label}  ·  ${shortcut}` : label}
      className={['icon-btn', active && 'is-active', className].filter(Boolean).join(' ')}
      {...rest}
    >
      {children}
    </button>
  );
}
