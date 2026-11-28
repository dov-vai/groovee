// Stands in for wailsjs/runtime/runtime in the phone build. The phone has no
// daemon pushing events, so listening never fires and unsubscribing is a no-op.
export const EventsOn = (_event: string, _callback: (...data: any[]) => void): (() => void) => () => {};
