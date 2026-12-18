import { Columns2, Grid2x2, Grid3x3, Keyboard, LayoutGrid, Moon, PanelLeft, Pause, Play, Square, Sun } from 'lucide-react';
import type { Layout, Theme } from '../lib/types';
import type { Phase } from '../player/phase';
import { IconButton } from './IconButton';

interface Props {
  total: number;
  counts: Record<Phase, number>;
  layout: Layout;
  onLayout: (l: Layout) => void;
  allPaused: boolean;
  onToggleAll: () => void;
  theme: Theme;
  onToggleTheme: () => void;
  onShortcuts: () => void;
  onToggleSidebar: () => void;
  focusName: string | null;
  onExitFocus: () => void;
}

const layouts: { value: Layout; label: string; key: string; icon: typeof Square }[] = [
  { value: 'auto', label: 'Auto layout', key: '0', icon: LayoutGrid },
  { value: '1', label: 'Single column', key: '1', icon: Square },
  { value: '2', label: '2 columns', key: '2', icon: Columns2 },
  { value: '3', label: '3 columns', key: '3', icon: Grid2x2 },
  { value: '4', label: '4 columns', key: '4', icon: Grid3x3 },
];

export function Toolbar(props: Props) {
  const { counts, total } = props;
  const problems = counts.error + counts.offline;
  return (
    <div className="toolbar">
      <IconButton label="Toggle sidebar" className="sidebar-toggle" onClick={props.onToggleSidebar}>
        <PanelLeft size={18} />
      </IconButton>
      <div className="toolbar-title">
        <h1>{props.focusName ? props.focusName : 'Live wall'}</h1>
        <div className="toolbar-sub">
          {props.focusName ? (
            <button className="link-btn" onClick={props.onExitFocus}>
              ← Back to all streams <kbd>Esc</kbd>
            </button>
          ) : (
            <>
              <span>
                {total} {total === 1 ? 'stream' : 'streams'}
              </span>
              {counts.live > 0 && (
                <span className="sub-live">
                  <span className="dot dot-live" /> {counts.live} live
                </span>
              )}
              {counts.connecting + counts.reconnecting > 0 && (
                <span className="sub-warn">{counts.connecting + counts.reconnecting} connecting</span>
              )}
              {problems > 0 && <span className="sub-error">{problems} with issues</span>}
              {counts.paused > 0 && <span className="muted">{counts.paused} paused</span>}
            </>
          )}
        </div>
      </div>

      <div className="toolbar-actions">
        <div className="segmented" role="radiogroup" aria-label="Grid layout">
          {layouts.map(({ value, label, key, icon: Icon }) => (
            <button
              key={value}
              role="radio"
              aria-checked={props.layout === value}
              aria-label={label}
              data-tip={`${label}  ·  ${key}`}
              className={props.layout === value ? 'is-active' : ''}
              onClick={() => props.onLayout(value)}
            >
              <Icon size={15} />
            </button>
          ))}
        </div>
        <button className="btn btn-ghost hide-mobile" onClick={props.onToggleAll} disabled={total === 0} data-tip="Shortcut · P">
          {props.allPaused ? <Play size={15} /> : <Pause size={15} />}
          {props.allPaused ? 'Resume all' : 'Pause all'}
        </button>
        <IconButton label={props.theme === 'dark' ? 'Light theme' : 'Dark theme'} shortcut="T" onClick={props.onToggleTheme}>
          {props.theme === 'dark' ? <Sun size={17} /> : <Moon size={17} />}
        </IconButton>
        <IconButton label="Keyboard shortcuts" shortcut="?" onClick={props.onShortcuts} className="hide-mobile">
          <Keyboard size={17} />
        </IconButton>
      </div>
    </div>
  );
}
