// Same shape as ScoreView in API_REFERENCE.md
export type MatchStatus = 'SCHEDULED' | 'LIVE' | 'HALF_TIME' | 'FINISHED'

export interface Match {
  match_id: number
  home_team: string
  away_team: string
  score: string
  minute: number
  status: MatchStatus
}
