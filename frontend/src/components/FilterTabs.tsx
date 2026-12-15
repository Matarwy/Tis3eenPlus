import type { StatusFilter } from '../services/api'

const tabs: { value: StatusFilter; label: string }[] = [
    { value: 'all', label: 'All' },
    { value: 'live', label: 'Live' },
    { value: 'scheduled', label: 'Scheduled' },
    { value: 'finished', label: 'Finished' },
]

interface Props {
    value: StatusFilter
    onChange: (value: StatusFilter) => void
}

export function FilterTabs({ value, onChange }: Props) {
    return (
        <nav className="filters">
            {tabs.map((tab) => (
                <button
                    key={tab.value}
                    type="button"
                    className={tab.value === value ? 'filter active' : 'filter'}
                    onClick={() => onChange(tab.value)}
                >
                    {tab.label}
                </button>
            ))}
        </nav>
    )
}