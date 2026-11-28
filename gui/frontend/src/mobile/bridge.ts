// The phone's half of the Wails bindings: JS asks the Kotlin host through
// window.GrooveeBridge, and the host answers by calling window.__grooveeReply.

declare global {
  interface Window {
    GrooveeBridge?: { call(id: number, method: string, argsJson: string): void };
    __grooveeReply?: (id: number, ok: boolean, payload: string) => void;
  }
}

type Pending = { resolve: (value: any) => void; reject: (err: Error) => void };

const pending = new Map<number, Pending>();
let nextId = 1;

window.__grooveeReply = (id, ok, payload) => {
  const p = pending.get(id);
  if (!p) return;
  pending.delete(id);
  if (!ok) return p.reject(new Error(payload));
  try {
    p.resolve(payload ? JSON.parse(payload) : null);
  } catch (e) {
    p.reject(e instanceof Error ? e : new Error(String(e)));
  }
};

/** Calls a Go method through the host; args are sent as a JSON array. */
export function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const bridge = window.GrooveeBridge;
  if (!bridge) return Promise.reject(new Error("the phone bridge is not available here"));
  return new Promise<T>((resolve, reject) => {
    const id = nextId++;
    pending.set(id, { resolve, reject });
    try {
      bridge.call(id, method, JSON.stringify(args));
    } catch (e) {
      pending.delete(id);
      reject(e instanceof Error ? e : new Error(String(e)));
    }
  });
}
