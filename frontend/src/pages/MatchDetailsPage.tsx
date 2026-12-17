import { CardsSummary } from '../components/CardsSummary'
import { MatchHeader } from '../components/MatchHeader'
import { Timeline } from '../components/Timeline'
import { useMatchDetails } from '../hooks/useMatchDetails'

export function MatchDetailsPage({ matchId }: { matchId: number }) {
  const { match, events, loading, error, stale, retry } = useMatchDetails(matchId)

  return (
    <main className="page details-page">
      <a className="back-link" href="/">
        ← All matches
      </a>

      {loading && <p className="message">Loading match...</p>}

      {error === 'not_found' && <p className="message">Match not found.</p>}

      {error === 'failed' && (
        <div className="message">
          <p>Could not load this match.</p>
          <button type="button" className="retry" onClick={retry}>
            Try again
          </button>
        </div>
      )}

      {match && (
        <>
          {stale && <p className="message notice">Connection lost. Retrying...</p>}
          <MatchHeader match={match} />
          <CardsSummary match={match} />
          <section aria-labelledby="match-timeline-title">
            <h2 className="section-title" id="match-timeline-title">Timeline</h2>
            <Timeline events={events} homeTeam={match.home_team} awayTeam={match.away_team} />
          </section>
        </>
      )}
    </main>
  )
}
