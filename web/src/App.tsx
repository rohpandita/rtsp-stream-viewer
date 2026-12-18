import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { RefreshCw, ServerCrash } from 'lucide-react';
import { AddStreamForm } from './components/AddStreamForm';
import { EmptyState } from './components/EmptyState';
import { ShortcutsDialog } from './components/ShortcutsDialog';
import { Sidebar } from './components/Sidebar';
import { StreamGrid } from './components/StreamGrid';
import type { TileHandle } from './components/StreamTile';
import { useToast } from './components/Toasts';
import { Toolbar } from './components/Toolbar';
import { useBackend } from './hooks/useBackend';
import { useHotkeys } from './hooks/useHotkeys';
import { usePageVisible } from './hooks/usePageVisible';
import { usePersistentState } from './hooks/usePersistentState';
import { UNDO_WINDOW_MS, useStreams } from './hooks/useStreams';
import { backendLabel } from './lib/api';
import type { DemoStream, Layout, StreamItem, Theme } from './lib/types';
import { usePhaseCounts } from './player/phaseStore';

const LAYOUTS: readonly Layout[] = ['auto', '1', '2', '3', '4'];
const THEMES: readonly Theme[] = ['dark', 'light'];
const isNarrow = () => window.matchMedia('(max-width: 960px)').matches;

export default function App() {
  const toast = useToast();
  const backend = useBackend();
  const { streams, loaded, add, rename, remove, reorder, refresh } = useStreams();
  const pageVisible = usePageVisible();

  const [layout, setLayout] = usePersistentState<Layout>('vantage.layout', 'auto', LAYOUTS);
  const [theme, setTheme] = usePersistentState<Theme>('vantage.theme', 'dark', THEMES);
  const [sidebarOpen, setSidebarOpen] = useState(() => !isNarrow());
  const [focusId, setFocusId] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [pausedIds, setPausedIds] = useState<ReadonlySet<string>>(() => new Set());
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [bulkAdding, setBulkAdding] = useState(false);

  const urlInputRef = useRef<HTMLInputElement>(null);
  const tiles = useRef(new Map<string, TileHandle>());

  const ids = useMemo(() => streams.map((s) => s.id), [streams]);
  const counts = usePhaseCounts(ids);
  const maxStreams = backend.config?.maxStreams ?? 16;
  const demoStreams = backend.config?.demoStreams ?? [];
  const existingUrls = useMemo(() => new Set(streams.map((s) => s.url)), [streams]);
  const availableDemos = demoStreams.filter((d) => !existingUrls.has(d.url));
  const focusStream = streams.find((s) => s.id === focusId) ?? null;
  const allPaused = streams.length > 0 && streams.every((s) => pausedIds.has(s.id));

  // Theme
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', theme === 'dark' ? '#0a0c11' : '#f5f6f9');
  }, [theme]);

  // Drop stale selection / focus when streams disappear.
  useEffect(() => {
    if (focusId && !ids.includes(focusId)) setFocusId(null);
    if (selectedId && !ids.includes(selectedId)) setSelectedId(null);
  }, [ids, focusId, selectedId]);

  // Re-sync the list when the backend comes back.
  const prevBackend = useRef(backend.state);
  useEffect(() => {
    if (prevBackend.current === 'offline' && backend.state === 'online') void refresh();
    prevBackend.current = backend.state;
  }, [backend.state, refresh]);

  const register = useCallback((id: string, handle: TileHandle | null) => {
    if (handle) tiles.current.set(id, handle);
    else tiles.current.delete(id);
  }, []);

  const togglePause = useCallback((id: string) => {
    setPausedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }, []);

  const toggleAll = useCallback(() => {
    setPausedIds(allPaused ? new Set() : new Set(ids));
  }, [allPaused, ids]);

  const toggleFocus = useCallback((id: string) => {
    setSelectedId(id);
    setFocusId((cur) => (cur === id ? null : id));
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }, []);

  const select = useCallback((id: string) => setSelectedId(id), []);

  const selectFromList = useCallback(
    (id: string) => {
      setSelectedId(id);
      tiles.current.get(id)?.scrollIntoView();
      if (isNarrow()) setSidebarOpen(false);
    },
    [],
  );

  const handleRemove = useCallback(
    (stream: StreamItem) => {
      const undo = remove(stream, (msg) =>
        toast.push({ kind: 'error', title: `Couldn't remove ${stream.name}`, description: msg }),
      );
      toast.push({
        kind: 'info',
        title: `Removed “${stream.name}”`,
        action: { label: 'Undo', onClick: undo },
        durationMs: UNDO_WINDOW_MS - 300,
      });
    },
    [remove, toast],
  );

  const handleRename = useCallback(
    async (id: string, name: string) => {
      try {
        await rename(id, name);
      } catch (err) {
        toast.push({ kind: 'error', title: 'Rename failed', description: (err as Error).message });
        throw err;
      }
    },
    [rename, toast],
  );

  const handleSnapshot = useCallback(
    (stream: StreamItem, ok: boolean) => {
      toast.push(
        ok
          ? { kind: 'success', title: 'Snapshot saved', description: `${stream.name}, saved to your downloads` }
          : { kind: 'error', title: 'Nothing to capture yet', description: 'Wait for the first frame to arrive.' },
      );
    },
    [toast],
  );

  const handleAdded = useCallback(
    (s: StreamItem) => {
      toast.push({ kind: 'success', title: `Added “${s.name}”`, description: 'Connecting to the camera…' });
      setSelectedId(s.id);
      setTimeout(() => tiles.current.get(s.id)?.scrollIntoView(), 50);
      if (isNarrow()) setSidebarOpen(false);
    },
    [toast],
  );

  const addMany = useCallback(
    async (list: DemoStream[]) => {
      setBulkAdding(true);
      let added = 0;
      const failures: string[] = [];
      for (const d of list) {
        try {
          await add(d.name, d.url);
          added++;
        } catch (err) {
          failures.push(`${d.name || d.url}: ${(err as Error).message}`);
        }
      }
      setBulkAdding(false);
      if (added) toast.push({ kind: 'success', title: `Added ${added} test ${added === 1 ? 'stream' : 'streams'}` });
      if (failures.length)
        toast.push({ kind: 'error', title: `${failures.length} could not be added`, description: failures[0] });
    },
    [add, toast],
  );

  const focusInput = useCallback(() => {
    setSidebarOpen(true);
    setTimeout(() => urlInputRef.current?.focus(), 60);
  }, []);

  // The stream keyboard actions apply to: selection, then focus, then the first stream.
  const target = () => selectedId ?? focusId ?? ids[0] ?? null;
  const withTarget = (fn: (id: string) => void) => () => {
    const id = target();
    if (id) fn(id);
  };
  const moveSelection = (delta: number) => () => {
    if (!ids.length) return;
    const cur = target();
    const i = cur ? ids.indexOf(cur) : -1;
    const next = ids[(i + delta + ids.length) % ids.length]!;
    setSelectedId(next);
    if (focusId) setFocusId(next);
    tiles.current.get(next)?.scrollIntoView();
  };

  useHotkeys({
    n: focusInput,
    '/': focusInput,
    Space: withTarget(togglePause),
    k: withTarget(togglePause),
    p: toggleAll,
    s: withTarget((id) => tiles.current.get(id)?.snapshot()),
    r: withTarget((id) => tiles.current.get(id)?.retry()),
    e: withTarget(toggleFocus),
    Enter: withTarget(toggleFocus),
    f: withTarget((id) => tiles.current.get(id)?.toggleFullscreen()),
    ArrowRight: moveSelection(1),
    ArrowLeft: moveSelection(-1),
    t: () => setTheme(theme === 'dark' ? 'light' : 'dark'),
    '?': () => setShortcutsOpen((o) => !o),
    '0': () => setLayout('auto'),
    '1': () => setLayout('1'),
    '2': () => setLayout('2'),
    '3': () => setLayout('3'),
    '4': () => setLayout('4'),
    Escape: () => {
      if (shortcutsOpen) setShortcutsOpen(false);
      else if (document.activeElement instanceof HTMLInputElement) document.activeElement.blur();
      else if (focusId) setFocusId(null);
      else if (isNarrow() && sidebarOpen) setSidebarOpen(false);
      else setSelectedId(null);
    },
  });

  const offline = backend.state === 'offline';

  return (
    <div className={`app${sidebarOpen ? '' : ' sidebar-collapsed'}`}>
      <Sidebar
        open={sidebarOpen}
        onClose={() => setSidebarOpen(false)}
        streams={streams}
        maxStreams={maxStreams}
        selectedId={selectedId}
        pausedIds={pausedIds}
        backend={backend.state}
        health={backend.health}
        onSelect={selectFromList}
        onFocus={toggleFocus}
        onTogglePause={togglePause}
        onRemove={handleRemove}
        form={
          <AddStreamForm
            inputRef={urlInputRef}
            demoStreams={demoStreams}
            existingUrls={existingUrls}
            atLimit={streams.length >= maxStreams}
            maxStreams={maxStreams}
            disabled={offline || bulkAdding}
            onAdd={add}
            onAdded={handleAdded}
            onAddMany={(list) => void addMany(list)}
          />
        }
      />

      <main className="main">
        <Toolbar
          total={streams.length}
          counts={counts}
          layout={layout}
          onLayout={setLayout}
          allPaused={allPaused}
          onToggleAll={toggleAll}
          theme={theme}
          onToggleTheme={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
          onShortcuts={() => setShortcutsOpen(true)}
          onToggleSidebar={() => setSidebarOpen((o) => !o)}
          focusName={focusStream?.name ?? null}
          onExitFocus={() => setFocusId(null)}
        />

        {offline && (
          <div className="banner" role="alert">
            <ServerCrash size={18} />
            <div>
              <strong>Can&apos;t reach the stream server.</strong>{' '}
              <span className="muted">
                Trying <span className="mono">{backendLabel()}</span> again every few seconds.
              </span>
            </div>
            <button className="btn btn-sm" onClick={() => void backend.recheck()}>
              <RefreshCw size={14} /> Retry
            </button>
          </div>
        )}

        {!loaded ? (
          <div className="grid" style={{ ['--cols' as string]: 2 }}>
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="tile tile-placeholder">
                <div className="tile-skeleton" />
              </div>
            ))}
          </div>
        ) : streams.length === 0 ? (
          <EmptyState
            demoStreams={availableDemos}
            onAddDemos={() => void addMany(availableDemos)}
            onFocusInput={focusInput}
            disabled={offline || bulkAdding}
          />
        ) : (
          <StreamGrid
            streams={streams}
            layout={layout}
            focusId={focusId}
            selectedId={selectedId}
            pausedIds={pausedIds}
            pageVisible={pageVisible}
            onSelect={select}
            onTogglePause={togglePause}
            onToggleFocus={toggleFocus}
            onRemove={handleRemove}
            onRename={handleRename}
            onSnapshot={handleSnapshot}
            onReorder={(next) => void reorder(next)}
            register={register}
          />
        )}
      </main>

      <ShortcutsDialog open={shortcutsOpen} onClose={() => setShortcutsOpen(false)} />
    </div>
  );
}
