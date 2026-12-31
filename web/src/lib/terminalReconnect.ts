// Reconnect pacing for the terminal WebSocket. Cloudflare closes idle sockets
// and restarts its edge servers, so the first re-attach must be immediate; only
// repeated failures back off.

export const reconnectDelay = (attempt: number): number => {
  if (attempt <= 1) return 150;
  return Math.min(1500 * Math.pow(1.5, attempt - 1), 6000);
};

// The banner is noise when the socket comes straight back: show it only after a
// reconnect has already failed once.
export const shouldAnnounceDrop = (attempt: number): boolean => attempt >= 1;
