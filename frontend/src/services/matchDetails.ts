import type { MatchDetails, TimelineResponse } from "./types";

export class NotFoundError extends Error {
  constructor() {
    super("match not found");
    this.name = "NotFoundError";
  }
}

async function getJson<T>(path: string, signal?: AbortSignal): Promise<T> {
  const response = await fetch(`/api/v1${path}`, { signal });
  if (response.status === 404) throw new NotFoundError();
  if (!response.ok)
    throw new Error(`Request failed with status ${response.status}`);
  return (await response.json()) as T;
}

export function fetchMatchDetails(
  matchId: number,
  signal?: AbortSignal,
): Promise<MatchDetails> {
  return getJson<MatchDetails>(`/matches/${matchId}`, signal);
}

export function fetchTimeline(
  matchId: number,
  afterSeq: number,
  signal?: AbortSignal,
): Promise<TimelineResponse> {
  return getJson<TimelineResponse>(
    `/matches/${matchId}/events?after_seq=${afterSeq}&limit=100`,
    signal,
  );
}
