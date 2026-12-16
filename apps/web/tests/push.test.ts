import { describe, expect, it } from 'vitest';
import { base64UrlToBytes } from '@/composables/usePush';

describe('base64UrlToBytes', () => {
  it('decodes the URL-safe, unpadded form VAPID keys use', () => {
    // "~~~" encodes to "fn5-" in base64url (with + replaced by -).
    expect([...base64UrlToBytes('fn5-')]).toEqual([0x7e, 0x7e, 0x7e]);
    // Unpadded input of a length that needs "==" padding.
    expect([...base64UrlToBytes('AQ')]).toEqual([1]);
    expect([...base64UrlToBytes('_w')]).toEqual([255]);
  });

  it('yields the 65-byte uncompressed P-256 point a real key encodes', () => {
    const key = 'BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8QcYP7DkM';
    const bytes = base64UrlToBytes(key);
    expect(bytes.length).toBe(65);
    expect(bytes[0]).toBe(0x04);
  });
});
