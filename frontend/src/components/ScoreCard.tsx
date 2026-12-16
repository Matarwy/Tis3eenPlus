import type { Match } from '../services/types'
import { StatusBadge } from './StatusBadge'
import { useScoreAnimation } from '../hooks/useScoreAnimation'

export function ScoreCard({ match }: { match: Match }) {
    const score = match.status === 'SCHEDULED' ? 'vs' : match.score.replace('-', ' - ')
    const scoreRef = useScoreAnimation<HTMLElement>(match.match_id, match.score)

    return (
        <a className="card match-card" href={`/matches/${match.match_id}`}>
            <StatusBadge status={match.status} minute={match.minute} />
            <div className="teams">
                <span className="match-team home">{match.home_team}</span>
                <strong className="score" ref={scoreRef}>{score}</strong>
                <span className="match-team">{match.away_team}</span>
            </div>
        </a>
    )
}