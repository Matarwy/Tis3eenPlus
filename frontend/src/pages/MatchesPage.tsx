import { useEffect, useState } from 'react'
import { FilterTabs } from '../components/FilterTabs'
import { ScoreCard } from '../components/ScoreCard'
import { fetchMatches, type StatusFilter } from '../services/api'
import type { Match } from '../services/types'

export function MatchesPage() {
    const [filter, setFilter] = useState<StatusFilter>('all')
    const [matches, setMatches] = useState<Match[]>([])
    const [loading, setLoading] = useState(true)
    const [error, setError] = useState(false)
    const [attempt, setAttempt] = useState(0)

    useEffect(() => {
        const controller = new AbortController()
        setLoading(true)
        setError(false)

        fetchMatches(filter, controller.signal)
            .then(setMatches)
            .catch((err: unknown) => {
                if (!(err instanceof DOMException && err.name === 'AbortError')) {
                    setError(true)
                }
            })
            .finally(() => {
                if (!controller.signal.aborted) setLoading(false)
            })

        return () => controller.abort()
    }, [filter, attempt])

    const ready = !loading && !error

    return (
        <main className="page">
            <FilterTabs value={filter} onChange={setFilter} />

            {loading && <p className="message">Loading matches...</p>}

            {error && (
                <div className="message">
                    <p>Could not load matches.</p>
                    <button type="button" className="retry" onClick={() => setAttempt((n) => n + 1)}>
                        Try again
                    </button>
                </div>
            )}

            {ready && matches.length === 0 && <p className="message">No matches found.</p>}

            {ready && matches.map((match) => <ScoreCard key={match.match_id} match={match} />)}
        </main>
    )
}