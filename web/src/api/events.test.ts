import { afterEach, beforeEach, expect, it, vi } from 'vitest';

class FakeEventSource {
  static readonly CLOSED = 2;
  static all: FakeEventSource[] = [];
  readyState = 1;
  onopen: () => void = () => {};
  onerror: () => void = () => {};
  handlers = new Map<string, (e: { data: string }) => void>();
  constructor(readonly url: string) {
    FakeEventSource.all.push(this);
  }
  addEventListener(name: string, handler: (e: { data: string }) => void) {
    this.handlers.set(name, handler);
  }
  close() {
    this.readyState = FakeEventSource.CLOSED;
  }
  send(name: string, data: unknown) {
    this.handlers.get(name)?.({ data: JSON.stringify(data) });
  }
}

// React only passes these two functions on, so the store runs without it.
let store: { subscribe: (w: () => void) => () => void; read: () => { connection: string; queries: unknown[] } };
vi.mock('react', () => ({
  useSyncExternalStore: (subscribe: typeof store.subscribe, read: typeof store.read) => {
    store = { subscribe, read };
    return read();
  },
}));

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal('EventSource', FakeEventSource);
  FakeEventSource.all = [];
});
afterEach(() => vi.useRealTimers());

it('reconnects after silence and after an error, and stops when unused', async () => {
  const { useTraffic } = await import('./events');
  useTraffic();
  const stop = store.subscribe(() => {});
  const [first] = FakeEventSource.all;
  first!.onopen();
  first!.send('recent', [{ id: 1 }]);
  first!.send('log', [{ id: 2 }]);
  expect(store.read()).toMatchObject({ connection: 'open', queries: [{ id: 1 }, { id: 2 }] });

  vi.advanceTimersByTime(29_000);
  first!.send('state', {});
  vi.advanceTimersByTime(29_000);
  expect(FakeEventSource.all).toHaveLength(1);
  vi.advanceTimersByTime(2_000);
  expect(store.read().connection).toBe('lost');
  expect(first!.readyState).toBe(FakeEventSource.CLOSED);
  expect(FakeEventSource.all).toHaveLength(2);

  // An HTTP error closes the EventSource for good, so the panel tries again.
  const second = FakeEventSource.all[1]!;
  second.close();
  second.onerror();
  vi.advanceTimersByTime(5_000);
  expect(FakeEventSource.all).toHaveLength(3);

  stop();
  vi.advanceTimersByTime(120_000);
  expect(FakeEventSource.all).toHaveLength(3);
  expect(FakeEventSource.all[2]!.readyState).toBe(FakeEventSource.CLOSED);
});
