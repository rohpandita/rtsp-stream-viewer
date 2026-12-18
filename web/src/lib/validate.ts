/**
 * Client-side mirror of the server's URL rules, so users get instant
 * feedback. The server remains the source of truth.
 */
export function validateRtspUrl(raw: string): string | null {
  const value = raw.trim();
  if (!value) return 'Enter an RTSP URL to add a stream';
  if (/\s/.test(value)) return 'Stream URL must not contain spaces';
  if (!/^rtsps?:\/\//i.test(value)) return 'URL must start with rtsp:// or rtsps://';
  let url: URL;
  try {
    // URL can't parse rtsp:// hosts consistently across browsers, so parse it
    // as http:// with the same authority.
    url = new URL(value.replace(/^rtsps?:/i, 'http:'));
  } catch {
    return "That doesn't look like a valid URL";
  }
  if (!url.hostname) return 'URL must include a host, e.g. rtsp://192.168.1.20:554/stream';
  if (url.port && (Number(url.port) < 1 || Number(url.port) > 65535)) return 'Port must be between 1 and 65535';
  return null;
}

/** Suggests a display name from the last path segment, like the server does. */
export function nameFromUrl(raw: string): string {
  try {
    const url = new URL(raw.trim().replace(/^rtsps?:/i, 'http:'));
    const segment = url.pathname.replace(/\/+$/, '').split('/').pop() || url.hostname;
    return segment
      .replace(/[-_]+/g, ' ')
      .split(' ')
      .filter(Boolean)
      .map((w) => w[0]!.toUpperCase() + w.slice(1))
      .join(' ');
  } catch {
    return '';
  }
}
