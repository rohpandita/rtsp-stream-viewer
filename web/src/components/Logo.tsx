export function Logo({ size = 34 }: { size?: number }) {
  return (
    <svg className="logo" width={size} height={size} viewBox="0 0 32 32" aria-hidden>
      <defs>
        <linearGradient id="logo-g" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="var(--accent)" />
          <stop offset="1" stopColor="var(--accent-2)" />
        </linearGradient>
      </defs>
      <rect width="32" height="32" rx="9" fill="var(--logo-bg)" />
      <rect x="6" y="6" width="9" height="9" rx="2.5" fill="url(#logo-g)" />
      <rect x="17" y="6" width="9" height="9" rx="2.5" fill="url(#logo-g)" opacity=".55" />
      <rect x="6" y="17" width="9" height="9" rx="2.5" fill="url(#logo-g)" opacity=".55" />
      <circle cx="21.5" cy="21.5" r="4" fill="var(--live)" className="logo-live" />
    </svg>
  );
}
