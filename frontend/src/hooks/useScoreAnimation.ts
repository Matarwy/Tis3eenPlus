import { useEffect, useRef } from 'react'

export function useScoreAnimation<T extends HTMLElement>(matchId: number, score: string) {
    const element = useRef<T>(null)
    const previous = useRef({ matchId, score })

    useEffect(() => {
        const last = previous.current
        previous.current = { matchId, score }

        if (last.matchId !== matchId || last.score === score) return
        if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return

        const animation = element.current?.animate(
            [
                { transform: 'scale(1)' },
                { transform: 'scale(1.08)' },
                { transform: 'scale(1)' },
            ],
            { duration: 320, easing: 'ease-out' },
        )

        return () => animation?.cancel()
    }, [matchId, score])

    return element
}