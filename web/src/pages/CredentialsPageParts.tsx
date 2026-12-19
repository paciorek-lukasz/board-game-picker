import { useEffect, useState } from "react";
import { describeError } from "../api/describeError";

/** Counts down the seconds a rate limit asks the visitor to wait. */
export function useCountdown(startSeconds: number | undefined) {
  const [secondsLeft, setSecondsLeft] = useState(0);
  useEffect(() => {
    setSecondsLeft(startSeconds ?? 0);
    if (!startSeconds) return;
    const timer = setInterval(() => setSecondsLeft((left) => Math.max(0, left - 1)), 1000);
    return () => clearInterval(timer);
  }, [startSeconds]);
  return secondsLeft;
}

export function describeSubmitFailure(error: unknown) {
  return error ? describeError(error) : undefined;
}
