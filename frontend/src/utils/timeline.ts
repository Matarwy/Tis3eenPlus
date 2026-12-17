import type { TimelineEvent } from "../services/types";

// Merge new events into the current list:
// - the same event_id is kept once (a repeated event is never shown twice)
// - the result is always ordered by seq
export function mergeEvents(
  current: TimelineEvent[],
  incoming: TimelineEvent[],
): TimelineEvent[] {
  const byId = new Map<string, TimelineEvent>();
  for (const event of [...current, ...incoming]) {
    byId.set(event.event_id ?? `seq-${event.seq}`, event);
  }
  return [...byId.values()].sort((a, b) => a.seq - b.seq);
}
