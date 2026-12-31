// Share links for the OpenSearch cluster view: the same URL is copied and
// embedded in the iframe snippet, so the query building lives here.

export interface ShareOptions {
  origin: string;
  embed: boolean;
  hideHeader: boolean;
  theme: 'auto' | 'dark' | 'light';
  refreshSec: number;
  token?: string | null;
}

export const buildShareUrl = (path: string, opts: ShareOptions): string => {
  const params = new URLSearchParams();
  params.set('tab', 'overview');
  if (opts.embed) params.set('embed', 'true');
  if (opts.hideHeader) params.set('header', 'false');
  if (opts.theme !== 'auto') params.set('theme', opts.theme);
  if (opts.refreshSec !== 30 && opts.refreshSec > 0) params.set('refresh', String(opts.refreshSec));
  if (opts.token) params.set('token', opts.token);
  return `${opts.origin}${path}?${params.toString()}`;
};

export const buildIframeCode = (url: string): string =>
  `<iframe src="${url}" width="100%" height="850" frameborder="0" allowfullscreen style="border: 0; border-radius: 8px;"></iframe>`;
