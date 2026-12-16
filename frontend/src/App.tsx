import { MatchDetailsPage } from './pages/MatchDetailsPage'
import { MatchesPage } from './pages/MatchesPage'

const DETAILS_PATH = /^\/matches\/(\d+)\/?$/

export default function App() {
    const details = DETAILS_PATH.exec(window.location.pathname)
  return (
    <>
      <header className="topbar">Tis3een+</header>
      {details ? <MatchDetailsPage matchId={Number(details[1])} /> : <MatchesPage />}
    </>
  )
}
