import { describe, expect, it } from 'vitest';
import { reconnectDelay, shouldAnnounceDrop } from './terminalReconnect';

describe('reconnectDelay', () => {
  it('retries the first drop almost immediately', () => {
    expect(reconnectDelay(1)).toBe(150);
  });

  it('backs off and caps', () => {
    expect(reconnectDelay(2)).toBe(2250);
    expect(reconnectDelay(3)).toBe(3375);
    expect(reconnectDelay(10)).toBe(6000);
  });
});

describe('shouldAnnounceDrop', () => {
  it('stays quiet until a reconnect has failed', () => {
    expect(shouldAnnounceDrop(0)).toBe(false);
    expect(shouldAnnounceDrop(1)).toBe(true);
  });
});
