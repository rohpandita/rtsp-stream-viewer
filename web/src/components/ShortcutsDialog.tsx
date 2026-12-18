import { useEffect, useRef } from 'react';
import { X } from 'lucide-react';

const groups: { title: string; items: [string[], string][] }[] = [
  {
    title: 'Streams',
    items: [
      [['N'], 'Add a stream'],
      [['Space'], 'Play / pause selected stream'],
      [['P'], 'Pause or resume all'],
      [['S'], 'Snapshot selected stream'],
      [['R'], 'Retry selected stream'],
    ],
  },
  {
    title: 'View',
    items: [
      [['E'], 'Focus selected stream'],
      [['F'], 'Fullscreen selected stream'],
      [['Esc'], 'Exit focus / close'],
      [['←', '→'], 'Select previous / next'],
      [['0'], 'Auto layout'],
      [['1', '–', '4'], 'Fixed columns'],
      [['T'], 'Toggle theme'],
      [['?'], 'Show this help'],
    ],
  },
];

export function ShortcutsDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const closeRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (open) closeRef.current?.focus();
  }, [open]);
  if (!open) return null;
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div
        className="modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="shortcuts-title"
        onClick={(e) => e.stopPropagation()}
        onKeyDown={(e) => e.key === 'Escape' && onClose()}
      >
        <div className="modal-head">
          <h2 id="shortcuts-title">Keyboard shortcuts</h2>
          <button ref={closeRef} className="icon-btn" aria-label="Close" onClick={onClose}>
            <X size={18} />
          </button>
        </div>
        <div className="shortcut-groups">
          {groups.map((g) => (
            <section key={g.title}>
              <h3>{g.title}</h3>
              <dl>
                {g.items.map(([keys, desc]) => (
                  <div className="shortcut" key={desc}>
                    <dt>{desc}</dt>
                    <dd>
                      {keys.map((k) => (k === '–' ? <span key={k}>–</span> : <kbd key={k}>{k}</kbd>))}
                    </dd>
                  </div>
                ))}
              </dl>
            </section>
          ))}
        </div>
        <p className="modal-foot muted">Tip: drag a tile by its grip to reorder the wall. Double-click a tile to focus it.</p>
      </div>
    </div>
  );
}
