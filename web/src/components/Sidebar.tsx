import type { ReactNode } from 'react';
import { Pause, Play, Trash2, X } from 'lucide-react';
import type { BackendState } from '../hooks/useBackend';
import { formatClock } from '../lib/format';
import type { Health, StreamItem } from '../lib/types';
import { phaseLabel } from '../player/phase';
import { usePhase } from '../player/phaseStore';
import { IconButton } from './IconButton';
import { Logo } from './Logo';

interface Props {
  open: boolean;
  onClose: () => void;
  form: ReactNode;
  streams: StreamItem[];
  maxStreams: number;
  selectedId: string | null;
  pausedIds: ReadonlySet<string>;
  backend: BackendState;
  health: Health | null;
  onSelect: (id: string) => void;
  onFocus: (id: string) => void;
  onTogglePause: (id: string) => void;
  onRemove: (stream: StreamItem) => void;
}

export function Sidebar(props: Props) {
  const { streams, maxStreams } = props;
  return (
    <>
      <div className={`scrim${props.open ? ' is-open' : ''}`} onClick={props.onClose} aria-hidden />
      <aside className={`sidebar${props.open ? ' is-open' : ''}`} aria-label="Streams">
        <div className="brand">
          <Logo />
          <div className="brand-text">
            <span className="brand-name">Vantage</span>
            <span className="brand-sub">RTSP Stream Viewer</span>
          </div>
          <IconButton label="Close panel" className="sidebar-close" onClick={props.onClose}>
            <X size={18} />
          </IconButton>
        </div>

        <section className="panel">
          <h2 className="panel-title">Add a stream</h2>
          {props.form}
        </section>

        <section className="panel panel-list">
          <h2 className="panel-title">
            Streams
            <span className="count mono">
              {streams.length}/{maxStreams}
            </span>
          </h2>
          {streams.length === 0 ? (
            <p className="list-empty">No streams yet. Add one above to start watching.</p>
          ) : (
            <ul className="stream-list">
              {streams.map((s) => (
                <StreamRow
                  key={s.id}
                  stream={s}
                  selected={props.selectedId === s.id}
                  paused={props.pausedIds.has(s.id)}
                  onSelect={props.onSelect}
                  onFocus={props.onFocus}
                  onTogglePause={props.onTogglePause}
                  onRemove={props.onRemove}
                />
              ))}
            </ul>
          )}
        </section>

        <footer className="sidebar-foot">
          <BackendStatus state={props.backend} health={props.health} />
        </footer>
      </aside>
    </>
  );
}

function StreamRow({
  stream,
  selected,
  paused,
  onSelect,
  onFocus,
  onTogglePause,
  onRemove,
}: {
  stream: StreamItem;
  selected: boolean;
  paused: boolean;
  onSelect: (id: string) => void;
  onFocus: (id: string) => void;
  onTogglePause: (id: string) => void;
  onRemove: (s: StreamItem) => void;
}) {
  const phase = usePhase(stream.id) ?? 'connecting';
  return (
    <li className={`stream-row${selected ? ' is-selected' : ''}`}>
      <button
        className="stream-row-main"
        onClick={() => onSelect(stream.id)}
        onDoubleClick={() => onFocus(stream.id)}
        title="Click to select · double-click to focus"
      >
        <span className={`dot dot-${phase}`} aria-label={phaseLabel[phase]} />
        <span className="stream-row-text">
          <span className="stream-row-name">{stream.name}</span>
          <span className="stream-row-url mono">{stream.url.replace(/^rtsps?:\/\//, '')}</span>
        </span>
      </button>
      <span className="stream-row-actions">
        <IconButton label={paused ? 'Play' : 'Pause'} onClick={() => onTogglePause(stream.id)}>
          {paused ? <Play size={14} /> : <Pause size={14} />}
        </IconButton>
        <IconButton label="Remove" className="danger" onClick={() => onRemove(stream)}>
          <Trash2 size={14} />
        </IconButton>
      </span>
    </li>
  );
}

function BackendStatus({ state, health }: { state: BackendState; health: Health | null }) {
  if (state === 'offline') {
    return (
      <div className="backend backend-offline">
        <span className="dot dot-error" /> Server offline
      </div>
    );
  }
  if (state === 'checking' || !health) {
    return (
      <div className="backend">
        <span className="dot dot-connecting" /> Connecting to server…
      </div>
    );
  }
  return (
    <div className="backend">
      <span className="dot dot-online" />
      <span>Server online</span>
      <span className="backend-meta mono">
        v{health.version} · up {formatClock(health.uptimeSec)}
        {!health.ffmpeg && ' · FFmpeg missing'}
      </span>
    </div>
  );
}
