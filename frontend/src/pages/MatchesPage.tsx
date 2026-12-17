import { ScoreCard } from '../components/ScoreCard'
import type { Match } from '../services/types'

// Sample data until the API is connected (T21)
const matches: Match[] = [
  { match_id: 1001, home_team: 'Barcelona', away_team: 'Real Madrid', score: '2-1', minute: 78, status: 'LIVE' },
  { match_id: 1002, home_team: 'Al Ahly', away_team: 'Zamalek', score: '1-1', minute: 45, status: 'HALF_TIME' },
  { match_id: 1003, home_team: 'Liverpool', away_team: 'Arsenal', score: '3-0', minute: 90, status: 'FINISHED' },
  { match_id: 1004, home_team: 'Milan', away_team: 'Inter', score: '0-0', minute: 0, status: 'SCHEDULED' },
]

export function MatchesPage() {
  return (
    <main className="page">
      {matches.map((match) => (
        <ScoreCard key={match.match_id} match={match} />
      ))}
    </main>
  )
}
