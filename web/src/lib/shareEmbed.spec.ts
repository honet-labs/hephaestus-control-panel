import { describe, expect, it } from 'vitest';
import { buildIframeCode, buildShareUrl } from './shareEmbed';

const base = {
  origin: 'https://hcp.example',
  embed: true,
  hideHeader: false,
  theme: 'auto' as const,
  refreshSec: 30,
  token: 'abc',
};

describe('buildShareUrl', () => {
  it('keeps only the parameters that differ from the defaults', () => {
    expect(buildShareUrl('/opensearch-cluster', base)).toBe(
      'https://hcp.example/opensearch-cluster?tab=overview&embed=true&token=abc',
    );
  });

  it('adds the optional view flags', () => {
    const url = buildShareUrl('/opensearch-cluster', {
      ...base,
      hideHeader: true,
      theme: 'dark',
      refreshSec: 60,
    });
    const params = new URL(url).searchParams;
    expect(params.get('header')).toBe('false');
    expect(params.get('theme')).toBe('dark');
    expect(params.get('refresh')).toBe('60');
  });

  it('omits the token when the caller has none', () => {
    expect(buildShareUrl('/opensearch-cluster', { ...base, token: null })).not.toContain('token=');
    expect(buildShareUrl('/opensearch-cluster', { ...base, token: '' })).not.toContain('token=');
  });

  it('drops a zero refresh interval', () => {
    expect(buildShareUrl('/opensearch-cluster', { ...base, refreshSec: 0 })).not.toContain('refresh=');
  });
});

describe('buildIframeCode', () => {
  it('embeds the URL', () => {
    expect(buildIframeCode('https://hcp.example/x?tab=overview')).toContain('src="https://hcp.example/x?tab=overview"');
  });
});
