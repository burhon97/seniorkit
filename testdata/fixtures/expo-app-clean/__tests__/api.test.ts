import { fetchNotes } from '../src/features/notes/api';

jest.mock('../src/lib/session', () => ({ getToken: jest.fn().mockResolvedValue('t') }));

function mockFetch(body: unknown, ok = true) {
  globalThis.fetch = jest.fn().mockResolvedValue({
    ok,
    status: ok ? 200 : 500,
    json: async () => body,
  }) as unknown as typeof fetch;
}

test('parses the notes', async () => {
  mockFetch([{ id: '1', title: 'A' }]);
  await expect(fetchNotes()).resolves.toEqual([{ id: '1', title: 'A' }]);
});

test('rejects an invalid response', async () => {
  mockFetch([{ id: 1 }]);
  await expect(fetchNotes()).rejects.toThrow();
});

test('rejects a server error', async () => {
  mockFetch({}, false);
  await expect(fetchNotes()).rejects.toThrow('Request failed: 500');
});
