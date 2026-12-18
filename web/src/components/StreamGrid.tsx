import { useCallback, useEffect, useRef, useState } from 'react';
import type { Layout, StreamItem } from '../lib/types';
import { StreamTile, type TileHandle } from './StreamTile';

interface Props {
  streams: StreamItem[];
  layout: Layout;
  focusId: string | null;
  selectedId: string | null;
  pausedIds: ReadonlySet<string>;
  pageVisible: boolean;
  onSelect: (id: string) => void;
  onTogglePause: (id: string) => void;
  onToggleFocus: (id: string) => void;
  onRemove: (stream: StreamItem) => void;
  onRename: (id: string, name: string) => Promise<void>;
  onSnapshot: (stream: StreamItem, ok: boolean) => void;
  onReorder: (ids: string[]) => void;
  register: (id: string, handle: TileHandle | null) => void;
}

const MIN_TILE_WIDTH = 300;

function autoColumns(n: number) {
  if (n <= 1) return 1;
  if (n <= 4) return 2;
  if (n <= 9) return 3;
  return 4;
}

/** The video wall: a responsive grid, or a focus layout with one large tile. */
export function StreamGrid(props: Props) {
  const { streams, layout, focusId, onReorder } = props;
  const gridRef = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(1200);
  const [dragId, setDragId] = useState<string | null>(null);
  const [overId, setOverId] = useState<string | null>(null);

  useEffect(() => {
    const el = gridRef.current;
    if (!el) return;
    const ro = new ResizeObserver(([entry]) => entry && setWidth(entry.contentRect.width));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const focusActive = focusId !== null && streams.some((s) => s.id === focusId);
  const wanted = layout === 'auto' ? autoColumns(streams.length) : Number(layout);
  // Never squeeze tiles below a usable width, whatever layout was picked.
  const columns = Math.max(1, Math.min(wanted, Math.floor(width / MIN_TILE_WIDTH) || 1, streams.length || 1));
  const railColumns = Math.max(2, Math.min(6, Math.floor(width / 220)));

  const handleDrop = useCallback(
    (targetId: string) => {
      if (!dragId || dragId === targetId) return;
      const ids = streams.map((s) => s.id);
      const from = ids.indexOf(dragId);
      const to = ids.indexOf(targetId);
      if (from < 0 || to < 0) return;
      ids.splice(to, 0, ...ids.splice(from, 1));
      onReorder(ids);
    },
    [dragId, streams, onReorder],
  );

  const endDrag = useCallback(() => {
    setDragId(null);
    setOverId(null);
  }, []);

  return (
    <div
      ref={gridRef}
      className={`grid${focusActive ? ' is-focus' : ''}`}
      style={{ ['--cols' as string]: focusActive ? railColumns : columns }}
    >
      {streams.map((s, i) => (
        <StreamTile
          key={s.id}
          stream={s}
          index={i}
          paused={props.pausedIds.has(s.id)}
          pageVisible={props.pageVisible}
          focused={focusActive && s.id === focusId}
          selected={props.selectedId === s.id}
          dropTarget={dragId !== null && overId === s.id && dragId !== s.id}
          dragging={dragId === s.id}
          onSelect={props.onSelect}
          onTogglePause={props.onTogglePause}
          onToggleFocus={props.onToggleFocus}
          onRemove={props.onRemove}
          onRename={props.onRename}
          onSnapshot={props.onSnapshot}
          register={props.register}
          onDragStart={setDragId}
          onDragEnter={setOverId}
          onDrop={handleDrop}
          onDragEnd={endDrag}
        />
      ))}
    </div>
  );
}
