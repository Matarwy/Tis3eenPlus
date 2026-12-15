import type { Match } from '../services/types'
import { StatusBadge } from './StatusBadge'

export function ScoreCard({ match }: { match: Match }) {
    const score = match.status === 'SCHEDULED' ? 'vs' : match.score.replace('-', ' - ')

    return (
        <a className="card" href={`/matches/${match.match_id}`}>
            <StatusBadge status={match.status} minute={match.minute} />
            <div className="teams">
                <span className="home">{match.home_team}</span>
                <strong className="score">{score}</strong>
                <span>{match.away_team}</span>
            </div>
        </a>
    )
}