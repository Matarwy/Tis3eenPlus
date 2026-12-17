import type { MatchDetails } from './types'

export type StatusFilter = 'all' | 'live' | 'upcoming' | 'scheduled' | 'finished'

interface MatchesResponse {
    matches: MatchDetails[]
}

export async function fetchMatches(
    status: StatusFilter,
    signal: AbortSignal,
    limit = 100,
    offset = 0,
): Promise<MatchDetails[]> {
    const response = await fetch(
        `/api/v1/matches?status=${status}&limit=${limit}&offset=${offset}`,
        { signal },
    )
    if (!response.ok) {
        throw new Error(`Request failed: ${response.status}`)
    }

    const data: MatchesResponse = await response.json()
    return data.matches
}

export async function fetchFeaturedMatch(signal: AbortSignal): Promise<MatchDetails | null> {
    const [ongoing] = await fetchMatches('live', signal, 1)
    if (ongoing) return ongoing

    const [nextMatch] = await fetchMatches('upcoming', signal, 1)
    return nextMatch ?? null
}
