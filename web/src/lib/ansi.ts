// ANSI Terminal Formatter & Parser for Container Logs
export const stripAnsi = (str: string): string => {
  if (!str) return '';
  return str
    .replace(/\x1b\[[0-9;]*[a-zA-Z]/g, '')
    .replace(/\x1b\].*?(\x07|\x1b\\)/g, '')
    .replace(/[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]/g, '');
};

export const formatAnsiToHtml = (raw: string): string => {
  if (!raw) return '';

  // 1. Sanitize HTML characters to prevent XSS injection
  let text = raw.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

  // 2. Parse ANSI SGR escape codes (\x1b[...m)
  const ansiRegex = /\x1b\[([0-9;]*)m/g;

  let hasAnsi = false;
  let openSpans = 0;

  text = text.replace(ansiRegex, (_, codes) => {
    hasAnsi = true;
    if (!codes || codes === '0' || codes === '00') {
      let close = '';
      while (openSpans > 0) {
        close += '</span>';
        openSpans--;
      }
      return close;
    }

    const codeList = codes.split(';');
    let style = '';
    for (const code of codeList) {
      switch (code) {
        case '1': // Bold
          style += 'font-weight: 700;';
          break;
        case '2': // Dim
          style += 'opacity: 0.85;';
          break;
        case '3': // Italic
          style += 'font-style: italic;';
          break;
        case '4': // Underline
          style += 'text-decoration: underline;';
          break;
        // High-contrast vibrant terminal colors
        case '30': // Black -> soft gray
        case '90': // Bright Black / Dark Gray -> soft slate-400 (never dark black)
          style += 'color: #94a3b8;';
          break;
        case '31': // Red
        case '91': // Bright Red
          style += 'color: #f87171;';
          break;
        case '32': // Green
        case '92': // Bright Green
          style += 'color: #34d399;';
          break;
        case '33': // Yellow
        case '93': // Bright Yellow
          style += 'color: #fbbf24;';
          break;
        case '34': // Blue
        case '94': // Bright Blue
          style += 'color: #60a5fa;';
          break;
        case '35': // Magenta
        case '95': // Bright Magenta
          style += 'color: #c084fc;';
          break;
        case '36': // Cyan
        case '96': // Bright Cyan
          style += 'color: #38bdf8;';
          break;
        case '37': // White
        case '97': // Bright White
          style += 'color: #f8fafc;';
          break;
        case '39': // Default text color
          style += 'color: #f1f5f9;';
          break;
      }
    }

    if (style) {
      openSpans++;
      return `<span style="${style}">`;
    }
    return '';
  });

  // Close any unclosed spans at the end
  while (openSpans > 0) {
    text += '</span>';
    openSpans--;
  }

  // Remove any remaining stray ANSI escape sequences
  text = text.replace(/\x1b\[[0-9;]*[a-zA-Z]/g, '');
  // Clean other unprintable characters (preserve newline, carriage return, tab)
  text = text.replace(/[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]/g, '');

  // If the log stream had NO ANSI color codes, apply graceful syntax highlighting
  if (!hasAnsi) {
    text = text.replace(
      /(\b\d{4}[-/]\d{2}[-/]\d{2}[ T]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?\b)/g,
      '<span style="color: #94a3b8;">$1</span>',
    );
    text = text.replace(/\b(INFO|info)\b/g, '<span style="color: #34d399; font-weight: 600;">$1</span>');
    text = text.replace(
      /\b(WARN|WARNING|warn|warning)\b/g,
      '<span style="color: #fbbf24; font-weight: 600;">$1</span>',
    );
    text = text.replace(
      /\b(ERROR|FATAL|PANIC|error|fatal|panic)\b/g,
      '<span style="color: #f87171; font-weight: 700;">$1</span>',
    );
    text = text.replace(/\b(DEBUG|debug|TRACE|trace)\b/g, '<span style="color: #38bdf8;">$1</span>');
  }

  return text;
};
