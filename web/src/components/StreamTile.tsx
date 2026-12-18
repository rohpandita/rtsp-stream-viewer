import { memo, useCallback, useEffect, useRef, useState, type DragEvent, type KeyboardEvent } from 'react';
import {
  AlertTriangle,
  Camera,
  Check,
  GripVertical,
  Maximize,
  Minimize,
  Minimize2,
  Pause,
  Pencil,
  Play,
  RotateCw,
  Scan,
  Trash2,
  Users,
  WifiOff,
} from 'lucide-react';
import { useStreamPlayer } from '../player/useStreamPlayer';
import { phaseLabel, phaseOf, type Phase } from '../player/phase';
import { clearPhase, setPhase } from '../player/phaseStore';
import { useInView } from '../hooks/usePageVisible';
import { useNow } from '../hooks/useNow';
import {
  formatBitrate,
  formatClock,
  formatCodec,
  formatResolution,
  qualityLabel,
  secondsSince,
  secondsUntil,
  slugify,
  timestampForFile,
} from '../lib/format';
import type { StreamItem } from '../lib/types';
import { IconButton } from './IconButton';

export interface TileHandle {
  toggleFullscreen: () => void;
  snapshot: () => void;
  retry: () => void;
  scrollIntoView: () => void;
}

interface Props {
  stream: StreamItem;
  index: number;
  paused: boolean;
  pageVisible: boolean;
  focused: boolean;
  selected: boolean;
  dropTarget: boolean;
  dragging: boolean;
  onSelect: (id: string) => void;
  onTogglePause: (id: string) => void;
  onToggleFocus: (id: string) => void;
  onRemove: (stream: StreamItem) => void;
  onRename: (id: string, name: string) => Promise<void>;
  onSnapshot: (stream: StreamItem, ok: boolean) => void;
  register: (id: string, handle: TileHandle | null) => void;
  onDragStart: (id: string) => void;
  onDragEnter: (id: string) => void;
  onDrop: (id: string) => void;
  onDragEnd: () => void;
}

function StreamTileImpl(props: Props) {
  const { stream, paused, pageVisible, focused, selected, index } = props;
  const tileRef = useRef<HTMLElement>(null);
  const inView = useInView(tileRef);
  // Off-screen tiles and hidden tabs stop receiving frames to save bandwidth.
  const wantFrames = !paused && inView && pageVisible;
  const { canvasRef, state, retry, snapshot } = useStreamPlayer(stream.id, { wantFrames });

  const status = state.server ?? stream.status;
  const phase: Phase = phaseOf(state, paused);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [dragArmed, setDragArmed] = useState(false);
  const now = useNow(phase === 'live' || phase === 'error' || phase === 'reconnecting');
  void now; // re-render driver for the clock and countdown

  useEffect(() => {
    setPhase(stream.id, phase);
  }, [stream.id, phase]);
  useEffect(() => () => clearPhase(stream.id), [stream.id]);

  const { onSnapshot } = props;
  const takeSnapshot = useCallback(() => {
    const ok = snapshot(`${slugify(stream.name)}_${timestampForFile()}.png`);
    onSnapshot(stream, ok);
  }, [snapshot, stream, onSnapshot]);

  const toggleFullscreen = useCallback(() => {
    const el = tileRef.current;
    if (!el) return;
    if (document.fullscreenElement) void document.exitFullscreen();
    else void el.requestFullscreen?.();
  }, []);

  useEffect(() => {
    const onChange = () => setIsFullscreen(document.fullscreenElement === tileRef.current);
    document.addEventListener('fullscreenchange', onChange);
    return () => document.removeEventListener('fullscreenchange', onChange);
  }, []);

  const { register } = props;
  useEffect(() => {
    register(stream.id, {
      toggleFullscreen,
      snapshot: takeSnapshot,
      retry,
      scrollIntoView: () => tileRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' }),
    });
    return () => register(stream.id, null);
  }, [register, stream.id, toggleFullscreen, takeSnapshot, retry]);

  const onDragStart = (e: DragEvent) => {
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', stream.id);
    props.onDragStart(stream.id);
  };

  const resolution = formatResolution(status.width, status.height);
  const showStats = phase === 'live' || phase === 'stalled' || phase === 'paused';

  const classes = [
    'tile',
    `phase-${phase}`,
    focused && 'is-focused',
    selected && 'is-selected',
    props.dropTarget && 'is-drop-target',
    props.dragging && 'is-dragging',
    state.hasFrame && 'has-frame',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <article
      ref={tileRef}
      className={classes}
      aria-label={`${stream.name}: ${phaseLabel[phase]}`}
      draggable={dragArmed}
      onDragStart={onDragStart}
      onDragEnter={() => props.onDragEnter(stream.id)}
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        e.preventDefault();
        props.onDrop(stream.id);
      }}
      onDragEnd={() => {
        setDragArmed(false);
        props.onDragEnd();
      }}
      onPointerDown={() => props.onSelect(stream.id)}
      onDoubleClick={(e) => {
        if ((e.target as HTMLElement).closest('button, input')) return;
        props.onToggleFocus(stream.id);
      }}
    >
      <div className="tile-media">
        <canvas ref={canvasRef} className="tile-canvas" aria-hidden />
        {!state.hasFrame && phase !== 'error' && phase !== 'paused' && <div className="tile-skeleton" />}
        <div className="tile-vignette" />
      </div>

      <header className="tile-top">
        <button
          className="tile-grip"
          aria-label={`Drag to reorder ${stream.name}`}
          title="Drag to reorder"
          onPointerDown={() => setDragArmed(true)}
          onPointerUp={() => setDragArmed(false)}
        >
          <GripVertical size={14} />
        </button>
        <StatusBadge phase={phase} liveSince={status.liveSince} />
        <TileName name={stream.name} index={index} onRename={(name) => props.onRename(stream.id, name)} />
      </header>

      <TileOverlay
        phase={phase}
        hasFrame={state.hasFrame}
        message={status.message}
        attempt={status.attempt}
        retryAt={status.retryAt}
        url={stream.url}
        onRetry={retry}
        onResume={() => props.onTogglePause(stream.id)}
      />

      <footer className="tile-controls" role="toolbar" aria-label={`${stream.name} controls`}>
        <IconButton
          label={paused ? 'Play' : 'Pause'}
          shortcut="Space"
          onClick={() => props.onTogglePause(stream.id)}
          className="primary-control"
        >
          {paused ? <Play size={16} /> : <Pause size={16} />}
        </IconButton>
        <IconButton label="Snapshot" shortcut="S" onClick={takeSnapshot} disabled={!state.hasFrame}>
          <Camera size={16} />
        </IconButton>
        {(phase === 'error' || phase === 'reconnecting' || phase === 'stalled') && (
          <IconButton label="Retry now" onClick={retry}>
            <RotateCw size={16} />
          </IconButton>
        )}
        <span className="spacer">
        {showStats && (
            <div className="tile-stats" aria-label="Stream statistics">
              {resolution && (
                <span className="chip" title={resolution}>
                  {qualityLabel(status.height)}
                </span>
              )}
              {status.codec && <span className="chip">{formatCodec(status.codec)}</span>}
              <span className="chip mono">{paused ? '—' : `${state.clientFps || Math.round(status.fps)} fps`}</span>
              <span className="chip mono hide-narrow">{formatBitrate(paused ? 0 : status.kbps)}</span>
              {status.viewers > 1 && (
                <span className="chip" title={`${status.viewers} viewers`}>
                  <Users size={11} /> {status.viewers}
                </span>
              )}
            </div>
          )}
        </span>
        <IconButton label={focused ? 'Exit focus' : 'Focus'} shortcut="E" onClick={() => props.onToggleFocus(stream.id)}>
          {focused ? <Minimize2 size={16} /> : <Scan size={16} />}
        </IconButton>
        <IconButton label={isFullscreen ? 'Exit fullscreen' : 'Fullscreen'} shortcut="F" onClick={toggleFullscreen}>
          {isFullscreen ? <Minimize size={16} /> : <Maximize size={16} />}
        </IconButton>
        <IconButton label="Remove" onClick={() => props.onRemove(stream)} className="danger">
          <Trash2 size={16} />
        </IconButton>
      </footer>
    </article>
  );
}

export const StreamTile = memo(StreamTileImpl);

function StatusBadge({ phase, liveSince }: { phase: Phase; liveSince?: string }) {
  return (
    <span className={`badge badge-${phase}`}>
      <span className="badge-dot" aria-hidden />
      {phaseLabel[phase]}
      {phase === 'live' && liveSince && <span className="badge-clock mono">{formatClock(secondsSince(liveSince))}</span>}
    </span>
  );
}

function TileName({ name, index, onRename }: { name: string; index: number; onRename: (n: string) => Promise<void> }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(name);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (editing) {
      inputRef.current?.focus();
      inputRef.current?.select();
    }
  }, [editing]);

  const commit = async () => {
    const next = draft.trim();
    setEditing(false);
    if (next && next !== name) {
      try {
        await onRename(next);
      } catch {
        setDraft(name);
      }
    } else {
      setDraft(name);
    }
  };

  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') void commit();
    if (e.key === 'Escape') {
      setDraft(name);
      setEditing(false);
    }
  };

  if (editing) {
    return (
      <span className="tile-name editing">
        <input
          ref={inputRef}
          value={draft}
          maxLength={60}
          aria-label="Stream name"
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={onKey}
          onBlur={() => void commit()}
        />
        <Check size={14} aria-hidden />
      </span>
    );
  }
  return (
    <button
      className="tile-name"
      title="Rename"
      onClick={() => {
        setDraft(name);
        setEditing(true);
      }}
    >
      <span className="tile-index mono">{index + 1}</span>
      <span className="tile-name-text">{name}</span>
      <Pencil size={12} className="tile-name-edit" aria-hidden />
    </button>
  );
}

interface OverlayProps {
  phase: Phase;
  hasFrame: boolean;
  message?: string;
  attempt?: number;
  retryAt?: string;
  url: string;
  onRetry: () => void;
  onResume: () => void;
}

function TileOverlay({ phase, hasFrame, message, attempt, retryAt, url, onRetry, onResume }: OverlayProps) {
  if (phase === 'live') return null;

  if (phase === 'paused') {
    return (
      <div className="tile-overlay is-paused">
        <button className="big-play" onClick={onResume} aria-label="Resume stream">
          <Play size={26} fill="currentColor" />
        </button>
      </div>
    );
  }

  if (phase === 'error') {
    const wait = secondsUntil(retryAt);
    return (
      <div className="tile-overlay is-error">
        <div className="overlay-card">
          <span className="overlay-icon danger">
            <AlertTriangle size={20} />
          </span>
          <div className="overlay-title">Can&apos;t play this stream</div>
          <p className="overlay-text">{message || 'The source could not be opened.'}</p>
          <div className="overlay-meta mono">
            {wait > 0 ? `Retrying in ${wait}s` : 'Retrying…'}
            {attempt ? ` · attempt ${attempt}` : ''}
          </div>
          <button className="btn btn-sm" onClick={onRetry}>
            <RotateCw size={14} /> Retry now
          </button>
        </div>
      </div>
    );
  }

  if (phase === 'offline') {
    return (
      <div className={`tile-overlay ${hasFrame ? 'is-dim' : ''}`}>
        <div className="overlay-pill">
          <WifiOff size={14} /> Server unreachable, reconnecting…
        </div>
      </div>
    );
  }

  if (phase === 'reconnecting' || phase === 'stalled') {
    const wait = secondsUntil(retryAt);
    return (
      <div className={`tile-overlay ${hasFrame ? 'is-dim' : ''}`}>
        <div className="overlay-pill">
          <span className="spinner sm" aria-hidden />
          {phase === 'stalled' ? 'No signal from camera…' : message || 'Reconnecting…'}
          {phase === 'reconnecting' && wait > 0 && <span className="mono muted"> {wait}s</span>}
        </div>
      </div>
    );
  }

  // connecting
  if (hasFrame) return null;
  return (
    <div className="tile-overlay">
      <div className="overlay-connecting">
        <span className="spinner" aria-hidden />
        <div className="overlay-title">Connecting to camera</div>
        <div className="overlay-url mono" title={url}>
          {url}
        </div>
      </div>
    </div>
  );
}
