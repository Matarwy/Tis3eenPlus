import type { MatchDetails } from '../services/types'
import { StatusBadge } from './StatusBadge'

// The API treats a time without a timezone as UTC, so do the same here
function formatStart(value: string): string {
  const hasZone = /(Z|[+-]\d\d:?\d\d)$/.test(value)
  const date = new Date(hasZone ? value : `${value}Z`)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

export function MatchHeader({ match }: { match: MatchDetails }) {
  const score = match.status === 'SCHEDULED' ? 'vs' : match.score.replace('-', ' - ')

  return (
    <section className="card details-header">
      <StatusBadge status={match.status} minute={match.minute} />
      <div className="teams">
        <span className="home">{match.home_team}</span>
        <strong className="score">{score}</strong>
        <span>{match.away_team}</span>
      </div>
      <p className="kickoff">Kick-off: {formatStart(match.start_time)}</p>
    </section>
  )
}
