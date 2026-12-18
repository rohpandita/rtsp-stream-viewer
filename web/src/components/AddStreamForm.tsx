import { useEffect, useRef, useState, type FormEvent, type Ref } from 'react';
import { AlertCircle, CheckCircle2, Link2, Loader2, Plus, Radar, Sparkles, Tag } from 'lucide-react';
import { api, ApiError } from '../lib/api';
import { formatCodec, formatResolution } from '../lib/format';
import type { DemoStream, ProbeResult, StreamItem } from '../lib/types';
import { nameFromUrl, validateRtspUrl } from '../lib/validate';

type ProbeState =
  | { kind: 'idle' }
  | { kind: 'testing' }
  | { kind: 'ok'; result: ProbeResult }
  | { kind: 'fail'; message: string };

interface Props {
  inputRef?: Ref<HTMLInputElement>;
  demoStreams: DemoStream[];
  existingUrls: ReadonlySet<string>;
  atLimit: boolean;
  maxStreams: number;
  disabled: boolean;
  onAdd: (name: string, url: string) => Promise<StreamItem>;
  onAdded: (stream: StreamItem) => void;
  onAddMany: (streams: DemoStream[]) => void;
}

export function AddStreamForm({
  inputRef,
  demoStreams,
  existingUrls,
  atLimit,
  maxStreams,
  disabled,
  onAdd,
  onAdded,
  onAddMany,
}: Props) {
  const [url, setUrl] = useState('');
  const [name, setName] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [touched, setTouched] = useState(false);
  const [probe, setProbe] = useState<ProbeState>({ kind: 'idle' });
  const [submitting, setSubmitting] = useState(false);
  const probeAbort = useRef<AbortController | null>(null);

  useEffect(() => () => probeAbort.current?.abort(), []);

  const liveError = touched && url ? validateRtspUrl(url) : null;
  const shownError = error ?? liveError;
  const suggestedName = nameFromUrl(url);
  const availableDemos = demoStreams.filter((d) => !existingUrls.has(d.url));

  const resetProbe = () => {
    probeAbort.current?.abort();
    setProbe({ kind: 'idle' });
  };

  const runProbe = async () => {
    const invalid = validateRtspUrl(url);
    setTouched(true);
    if (invalid) {
      setError(invalid);
      return;
    }
    probeAbort.current?.abort();
    const ctrl = new AbortController();
    probeAbort.current = ctrl;
    setProbe({ kind: 'testing' });
    try {
      const result = await api.probe(url.trim(), ctrl.signal);
      setProbe({ kind: 'ok', result });
    } catch (err) {
      if (ctrl.signal.aborted) return;
      setProbe({ kind: 'fail', message: err instanceof Error ? err.message : 'Test failed' });
    }
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setTouched(true);
    const invalid = validateRtspUrl(url);
    if (invalid) {
      setError(invalid);
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const created = await onAdd(name.trim(), url.trim());
      onAdded(created);
      setUrl('');
      setName('');
      setTouched(false);
      resetProbe();
    } catch (err) {
      setError(err instanceof ApiError || err instanceof Error ? err.message : 'Could not add the stream');
    } finally {
      setSubmitting(false);
    }
  };

  const fillDemo = (d: DemoStream) => {
    setUrl(d.url);
    setName(d.name);
    setError(null);
    setTouched(true);
    resetProbe();
  };

  return (
    <form className="add-form" onSubmit={submit} noValidate>
      <label className="field-label" htmlFor="stream-url">
        RTSP URL
      </label>
      <div className={`field${shownError ? ' has-error' : ''}`}>
        <Link2 size={15} className="field-icon" aria-hidden />
        <input
          id="stream-url"
          ref={inputRef}
          className="mono"
          type="url"
          inputMode="url"
          autoComplete="off"
          spellCheck={false}
          placeholder="rtsp://camera.local:554/stream"
          value={url}
          disabled={disabled}
          aria-invalid={Boolean(shownError)}
          aria-describedby="stream-url-help"
          onChange={(e) => {
            setUrl(e.target.value);
            setError(null);
            resetProbe();
          }}
          onBlur={() => setTouched(true)}
        />
        <kbd className="field-kbd" aria-hidden>
          N
        </kbd>
      </div>
      <div id="stream-url-help" className={`field-help${shownError ? ' is-error' : ''}`}>
        {shownError ? (
          <>
            <AlertCircle size={13} aria-hidden /> {shownError}
          </>
        ) : (
          'Credentials can go in the URL: rtsp://user:pass@host/path'
        )}
      </div>

      <label className="field-label" htmlFor="stream-name">
        Name <span className="muted">(optional)</span>
      </label>
      <div className="field">
        <Tag size={15} className="field-icon" aria-hidden />
        <input
          id="stream-name"
          type="text"
          autoComplete="off"
          maxLength={60}
          placeholder={suggestedName || 'Front door'}
          value={name}
          disabled={disabled}
          onChange={(e) => setName(e.target.value)}
        />
      </div>

      <ProbeResultView probe={probe} />

      <div className="add-actions">
        <button
          type="button"
          className="btn btn-ghost"
          onClick={() => void runProbe()}
          disabled={disabled || !url || probe.kind === 'testing'}
        >
          {probe.kind === 'testing' ? <Loader2 size={15} className="spin" /> : <Radar size={15} />}
          Test
        </button>
        <button type="submit" className="btn btn-primary" disabled={disabled || submitting || atLimit || !url}>
          {submitting ? <Loader2 size={15} className="spin" /> : <Plus size={15} />}
          Add stream
        </button>
      </div>
      {atLimit && <div className="field-help is-error">You've reached the limit of {maxStreams} streams.</div>}

      {availableDemos.length > 0 && (
        <div className="demo-block">
          <div className="demo-head">
            <span>
              <Sparkles size={13} aria-hidden /> Test streams
            </span>
            {availableDemos.length > 1 && (
              <button type="button" className="link-btn" onClick={() => onAddMany(availableDemos)} disabled={disabled}>
                Add all
              </button>
            )}
          </div>
          <div className="demo-chips">
            {availableDemos.map((d) => (
              <button key={d.url} type="button" className="demo-chip" onClick={() => fillDemo(d)} title={d.url}>
                {d.name || nameFromUrl(d.url)}
              </button>
            ))}
          </div>
        </div>
      )}
    </form>
  );
}

function ProbeResultView({ probe }: { probe: ProbeState }) {
  if (probe.kind === 'idle') return null;
  if (probe.kind === 'testing') {
    return (
      <div className="probe probe-testing" role="status">
        <Loader2 size={14} className="spin" /> Connecting to the source…
      </div>
    );
  }
  if (probe.kind === 'fail') {
    return (
      <div className="probe probe-fail" role="alert">
        <AlertCircle size={14} /> {probe.message}
      </div>
    );
  }
  const r = probe.result;
  return (
    <div className="probe probe-ok" role="status">
      <CheckCircle2 size={14} />
      <span>Reachable</span>
      <span className="probe-specs mono">
        {[formatCodec(r.codec), formatResolution(r.width, r.height), r.fps ? `${r.fps} fps` : '', `${r.latencyMs} ms`]
          .filter(Boolean)
          .join(' · ')}
      </span>
    </div>
  );
}
