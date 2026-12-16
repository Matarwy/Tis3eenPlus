import type { MatchDetails } from '../services/types'

export function CardsSummary({ match }: { match: MatchDetails }) {
  const rows = [
    { side: 'home', team: match.home_team, cards: match.cards.home },
    { side: 'away', team: match.away_team, cards: match.cards.away },
  ]

  return (
    <section className="card cards-summary" aria-label="Cards">
      {rows.map(({ side, team, cards }) => (
        <div key={side} className="cards-row">
          <span className="cards-team">{team}</span>
          <span className="card-count" title="Yellow cards">
            {`🟨 ${cards.yellow}`}
          </span>
          <span className="card-count" title="Red cards">
            {`🟥 ${cards.red}`}
          </span>
        </div>
      ))}
    </section>
  )
}
