import type { MatchDetails } from '../services/types'
import { StatusBadge } from './StatusBadge'
import { useScoreAnimation } from '../hooks/useScoreAnimation'

const kickoffFormat = new Intl.DateTimeFormat(undefined, {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
})

export function ScoreCard({ match }: { match: MatchDetails }) {
    const kickoff = new Date(match.start_time)
    const score = match.status === 'SCHEDULED' ? 'vs' : match.score.replace('-', ' - ')
    const scoreRef = useScoreAnimation<HTMLElement>(match.match_id, match.score)

    return (
        <a className="card match-card" href={`/matches/${match.match_id}`}>
            <div className="match-card-meta">
                <StatusBadge status={match.status} minute={match.minute} startTime={match.start_time} />
                {!Number.isNaN(kickoff.getTime()) && (
                    <time className="match-card-kickoff" dateTime={match.start_time}>
                        {kickoffFormat.format(kickoff)}
                    </time>
                )}
            </div>
            <div className="teams">
                <span className="match-team home">{match.home_team}</span>
                <strong className="score" ref={scoreRef}>{score}</strong>
                <span className="match-team">{match.away_team}</span>
            </div>
        </a>
    )
}
