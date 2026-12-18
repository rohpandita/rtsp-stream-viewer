import { ArrowLeft, Plus, Radar, Sparkles, Video } from 'lucide-react';
import type { DemoStream } from '../lib/types';

interface Props {
  demoStreams: DemoStream[];
  onAddDemos: () => void;
  onFocusInput: () => void;
  disabled: boolean;
}

export function EmptyState({ demoStreams, onAddDemos, onFocusInput, disabled }: Props) {
  return (
    <div className="empty">
      <div className="empty-art" aria-hidden>
        <span />
        <span />
        <span />
        <span className="empty-art-cam">
          <Video size={22} />
        </span>
      </div>
      <h2>Your video wall is empty</h2>
      <p>Add an RTSP camera or stream and it will play here live, right in your browser.</p>
      <ol className="empty-steps">
        <li>
          <span className="step-icon">
            <ArrowLeft size={14} />
          </span>
          Paste an <code className="mono">rtsp://</code> URL in the panel
        </li>
        <li>
          <span className="step-icon">
            <Radar size={14} />
          </span>
          Test the connection (optional)
        </li>
        <li>
          <span className="step-icon">
            <Plus size={14} />
          </span>
          Add it: playback starts in a second or two
        </li>
      </ol>
      <div className="empty-actions">
        <button className="btn btn-ghost" onClick={onFocusInput}>
          Enter a URL <kbd>N</kbd>
        </button>
        {demoStreams.length > 0 && (
          <button className="btn btn-primary" onClick={onAddDemos} disabled={disabled}>
            <Sparkles size={15} /> Add {demoStreams.length} test streams
          </button>
        )}
      </div>
    </div>
  );
}
