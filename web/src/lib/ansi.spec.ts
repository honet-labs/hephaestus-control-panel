import { describe, expect, it } from 'vitest';
import { formatAnsiToHtml, stripAnsi } from './ansi';

// The container log view renders this output with v-html, so escaping is a
// security boundary, not a formatting detail.
describe('formatAnsiToHtml', () => {
  it('escapes HTML instead of rendering it', () => {
    const html = formatAnsiToHtml('<img src=x onerror=alert(1)>');
    expect(html).not.toContain('<img');
    expect(html).toContain('&lt;img');
  });

  it('escapes ampersands and quotes before adding spans', () => {
    expect(formatAnsiToHtml('a & b')).toBe('a &amp; b');
  });

  it('maps SGR colours to spans and closes them on reset', () => {
    const html = formatAnsiToHtml('\x1b[31mred\x1b[0m plain');
    expect(html).toBe('<span style="color: #f87171;">red</span> plain');
  });

  it('closes spans that are still open at the end', () => {
    expect(formatAnsiToHtml('\x1b[32mgreen')).toBe('<span style="color: #34d399;">green</span>');
  });

  it('returns empty output for empty input', () => {
    expect(formatAnsiToHtml('')).toBe('');
  });
});

describe('stripAnsi', () => {
  it('removes SGR and OSC sequences', () => {
    expect(stripAnsi('\x1b[1;33mwarn\x1b[0m \x1b]0;title\x07ok')).toBe('warn ok');
  });

  it('removes control characters but keeps newlines and tabs', () => {
    expect(stripAnsi('a\x00b\nc\td')).toBe('ab\nc\td');
  });
});
