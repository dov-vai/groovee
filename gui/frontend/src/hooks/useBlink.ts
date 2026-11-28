import { useState } from "react";

// Blinking a light (a piece, or the whole device) takes a moment and can fail.
// A failure is shown by the button that caused it, rather than in the window's
// banner far from where you're looking.

export interface Blink {
  blinking: boolean;
  /** Why the last blink failed; "" when it didn't. */
  error: string;
  run: () => void;
}

export function useBlink(blink: () => Promise<void>): Blink {
  const [blinking, setBlinking] = useState(false);
  const [error, setError] = useState("");
  const run = async () => {
    setBlinking(true);
    setError("");
    try {
      await blink();
    } catch (e) {
      setError(`Couldn't blink: ${e}`);
    } finally {
      setBlinking(false);
    }
  };
  return { blinking, error, run: () => void run() };
}
