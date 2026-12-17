import type { MatchDetails } from '../services/types'

export function CardsSummary({ match }: { match: MatchDetails }) {
  const rows = [
    { side: 'home', team: match.home_team, cards: match.cards.home },
    { side: 'away', team: match.away_team, cards: match.cards.away },
  ]

  return (
    <section className="cards-summary" aria-labelledby="match-cards-title">
      <h2 className="section-title" id="match-cards-title">Cards</h2>
      <div className="cards-grid">
        {rows.map(({ side, team, cards }) => (
          <div key={side} className="cards-row">
            <h3 className="cards-team">{team}</h3>
            <div className="cards-counts">
              <span className="card-count card-count-yellow">Yellow <strong>{cards.yellow}</strong></span>
              <span className="card-count card-count-red">Red <strong>{cards.red}</strong></span>
            </div>
          </div>
        ))}
      </div>
    </section>
  )
}
