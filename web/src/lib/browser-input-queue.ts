import type { SharedBrowserInput } from "./types";

export function createBrowserInputQueue(send: (events: SharedBrowserInput[]) => Promise<unknown>) {
  let tail = Promise.resolve<unknown>(undefined);
  return (events: SharedBrowserInput[]) => {
    const request = tail.then(() => send(events));
    // Report each failure to its caller while allowing the next batch through.
    // Never retry a partially delivered mouse/key batch.
    tail = request.catch(() => undefined);
    return request;
  };
}
