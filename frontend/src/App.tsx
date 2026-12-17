import { MatchDetailsPage } from './pages/MatchDetailsPage'
import { MatchesPage } from './pages/MatchesPage'

const DETAILS_PATH = /^\/matches\/(\d+)\/?$/

export default function App() {
    const details = DETAILS_PATH.exec(window.location.pathname)
  return (
    <>
      <header className="topbar">
        <div className="topbar-inner">
          <span className="brand">
            Tis3een<span className="brand-accent">+</span>
          </span>
          <nav aria-label="Main navigation">
            <a
              className="topbar-link"
              href="/"
              aria-current={details ? undefined : 'page'}
            >
              Matches
            </a>
          </nav>
        </div>
      </header>
      {details ? <MatchDetailsPage matchId={Number(details[1])} /> : <MatchesPage />}
      <footer className="site-footer">
      <div className="site-footer-inner">
        <span>Tis3een+</span>
        <a href="https://github.com/Matarwy/Tis3eenPlus">Source code</a>
      </div>
    </footer>
    </>
  )
}
