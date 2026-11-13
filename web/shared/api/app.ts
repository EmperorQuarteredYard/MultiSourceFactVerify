/**
 * The one place the three front-ends build their client (ADR-045).
 *
 * A page calls `createAppClient()` and gets a client with the demo transport
 * already wired, plus a session store. Mode comes from `<body data-msfv-mode>`,
 * `?api=live` or `configure({mode:'live'})` — never from the component tree.
 */
import { createClient, DEMO, LIVE, openSocket, type Client, type Mode } from './client';
import { createLiveTransport } from './live';
import { createStore, type Store } from './transport';
import { createMockTransport, type MockOptions } from '../mock/transport';
import { connect as connectMockSocket, type SocketLike, type SocketOptions } from '../mock/socket';

export interface AppClient {
  client: Client;
  session: Store<unknown>;
  /** Demo handle (route log, world). */
  mock: ReturnType<typeof createMockTransport>;
  openSocket(options?: SocketOptions): SocketLike;
  configure(next: Parameters<Client['configure']>[0]): ReturnType<Client['configure']>;
}

export interface AppClientOptions extends MockOptions {
  /** Persisted session (the side panel stores it in chrome.storage). */
  session?: Store<unknown>;
  mode?: Mode;
  baseUrl?: string;
}

export function createAppClient(opts: AppClientOptions = {}): AppClient {
  const session = opts.session ?? createStore();
  const mock = createMockTransport({ world: opts.world, latencyMs: opts.latencyMs, log: opts.log });
  // The live transport resolves URLs through the client's current base, so it
  // needs a handle that is assigned after construction.
  const self = { client: null as unknown as Client };
  const live = createLiveTransport({ baseUrl: () => self.client.baseUrl });

  const client = createClient({ live, mock, session });
  self.client = client;
  client.configure({ mode: opts.mode, baseUrl: opts.baseUrl });

  return {
    client,
    session,
    mock,
    configure: (next) => client.configure(next),
    openSocket(socketOpts: SocketOptions = {}) {
      return openSocket(
        { mode: client.mode, wsUrl: client.wsUrl, script: socketOpts.script },
        {
          mockSocket: (o) => connectMockSocket(mock.world, { script: (o.script as never) ?? null }),
        },
      );
    },
  };
}

export { DEMO, LIVE };
export type { Mode, Client, Store };
