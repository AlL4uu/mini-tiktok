import { useEffect, useRef, useState } from 'react'
import { NavLink, useLocation } from 'react-router-dom'

export const FEED_REFRESH_EVENT = 'feed:refresh'
export const FEED_REFRESH_DONE_EVENT = 'feed:refresh-done'

const MIN_SPIN_MS = 1000

const items = [
  { to: '/', label: '首页', end: true },
  { to: '/publish', label: '投稿' },
  { to: '/me', label: '我' },
]

export function BottomNav() {
  const location = useLocation()
  const [homeRefreshing, setHomeRefreshing] = useState(false)
  const startedAtRef = useRef(0)
  const hideTimerRef = useRef(0)

  useEffect(() => {
    const onDone = () => {
      const wait = Math.max(0, MIN_SPIN_MS - (Date.now() - startedAtRef.current))
      window.clearTimeout(hideTimerRef.current)
      hideTimerRef.current = window.setTimeout(() => setHomeRefreshing(false), wait)
    }
    window.addEventListener(FEED_REFRESH_DONE_EVENT, onDone)
    return () => {
      window.removeEventListener(FEED_REFRESH_DONE_EVENT, onDone)
      window.clearTimeout(hideTimerRef.current)
    }
  }, [])

  return (
    <nav className="bottom-nav" aria-label="主导航">
      {items.map((item) => (
        <NavLink
          key={item.to}
          to={item.to}
          end={item.end}
          className={({ isActive }) => (isActive ? 'nav-item active' : 'nav-item')}
          onDoubleClick={(e) => {
            if (item.to !== '/' || location.pathname !== '/') return
            e.preventDefault()
            window.clearTimeout(hideTimerRef.current)
            startedAtRef.current = Date.now()
            setHomeRefreshing(true)
            window.dispatchEvent(new Event(FEED_REFRESH_EVENT))
          }}
        >
          {item.to === '/' && homeRefreshing ? (
            <span className="nav-refresh-icon" aria-label="刷新中">
              <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden>
                <path
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  d="M21 12a9 9 0 1 1-2.64-6.36"
                />
                <path
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  d="M21 3v6h-6"
                />
              </svg>
            </span>
          ) : (
            item.label
          )}
        </NavLink>
      ))}
    </nav>
  )
}
