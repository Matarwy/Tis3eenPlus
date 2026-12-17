// Same shape as ScoreView in API_REFERENCE.md
export type MatchStatus = "SCHEDULED" | "LIVE" | "HALF_TIME" | "FINISHED";

export interface Match {
  match_id: number;
  home_team: string;
  away_team: string;
  score: string;
  minute: number;
  status: MatchStatus;
}

export interface CardCount {
  yellow: number;
  red: number;
}

// MatchView in API_REFERENCE.md: ScoreView plus start time and cards
export interface MatchDetails extends Match {
  start_time: string;
  cards: { home: CardCount; away: CardCount };
  updated_at: string;
}

export type EventType =
  | "KICKOFF"
  | "GOAL"
  | "YELLOW_CARD"
  | "RED_CARD"
  | "HALF_TIME"
  | "SECOND_HALF"
  | "FULL_TIME";

// One timeline event (route 5 in API_REFERENCE.md)
export interface TimelineEvent {
  event_id?: string;
  seq: number;
  type: EventType;
  minute: number;
  score: string;
  team?: "home" | "away";
  player?: string;
  reason?: "STRAIGHT_RED" | "SECOND_YELLOW";
  ts: string;
}

export interface TimelineResponse {
  match_id: number;
  events: TimelineEvent[];
}
