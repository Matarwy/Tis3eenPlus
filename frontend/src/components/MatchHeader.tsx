import type { MatchDetails } from '../services/types'
import { StatusBadge } from './StatusBadge'

// The API treats a time without a timezone as UTC, so do the same here
function formatStart(value: string): string {
  const hasZone = /(Z|[+-]\d\d:?\d\d)$/.test(value)
  const date = new Date(hasZone ? value : `${value}Z`)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

export function MatchHeader({ match }: { match: MatchDetails }) {
  const scheduled = match.status === 'SCHEDULED'
  const showElapsedMinute = match.status === 'HALF_TIME' || match.status === 'FINISHED'

  return (
    <section className="details-header" aria-labelledby="match-title">
      <div className="details-match-state">
        <StatusBadge status={match.status} minute={match.minute} startTime={match.start_time} />
        {showElapsedMinute && <span className="details-minute">{match.minute}′</span>}
      </div>
      <h1 className="details-matchup" id="match-title">
        <span className="details-team">{match.home_team}</span>
        <strong className="details-score">{scheduled ? 'vs' : match.score.replace('-', ' – ')}</strong>
        <span className="details-team">{match.away_team}</span>
      </h1>
      <p className="kickoff">Kick-off: {formatStart(match.start_time)}</p>
    </section>
  )
}
