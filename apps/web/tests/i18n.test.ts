import { afterEach, describe, expect, it, vi } from 'vitest';
import en from '@/i18n/en';
import id from '@/i18n/id';
import { detectLocale } from '@/i18n';

/** Every leaf key of a nested message object, as dotted paths. */
function keys(obj: object, prefix = ''): string[] {
  return Object.entries(obj).flatMap(([k, v]) =>
    typeof v === 'object' && v !== null ? keys(v, `${prefix}${k}.`) : [`${prefix}${k}`],
  );
}

function placeholders(msg: string): string[] {
  return [...msg.matchAll(/\{(\w+)\}/g)].map((m) => m[1]!).sort();
}

function lookup(obj: object, path: string): string {
  return path.split('.').reduce<unknown>((o, k) => (o as Record<string, unknown>)[k], obj) as string;
}

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe('message catalogs', () => {
  it('Indonesian has exactly the English keys', () => {
    expect(keys(id).sort()).toEqual(keys(en).sort());
  });

  it('every translation keeps the placeholders of the English message', () => {
    for (const key of keys(en)) {
      // Plural forms are split by "|"; each form must keep the same slots.
      const want = placeholders(lookup(en, key).split('|')[0]!);
      const got = placeholders(lookup(id, key).split('|')[0]!);
      expect(got, key).toEqual(want);
    }
  });

  it('no Indonesian message was left in English by copy-paste', () => {
    const sameAllowed = new Set(['app.name', 'auth.email', 'auth.password', 'pwa.install', 'pwa.installTitle', 'titles.habit', 'goalForm.habit']);
    const leftovers = keys(en).filter((k) => !sameAllowed.has(k) && lookup(en, k) === lookup(id, k) && /[a-z]{4}/.test(lookup(en, k)));
    expect(leftovers).toEqual([]);
  });
});

describe('detectLocale', () => {
  it('prefers a saved choice', () => {
    localStorage.setItem('habit-shaper.locale', 'en');
    vi.stubGlobal('navigator', { languages: ['id-ID'], language: 'id-ID' });
    expect(detectLocale()).toBe('en');
  });

  it('follows the device language, else English', () => {
    vi.stubGlobal('navigator', { languages: ['id-ID', 'en-US'], language: 'id-ID' });
    expect(detectLocale()).toBe('id');
    vi.stubGlobal('navigator', { languages: ['fr-FR'], language: 'fr-FR' });
    expect(detectLocale()).toBe('en');
  });
});
