import { NavLink } from 'react-router-dom'

const items = [
  { to: '/', label: '首页', end: true },
  { to: '/publish', label: '投稿' },
  { to: '/me', label: '我' },
]

export function BottomNav() {
  return (
    <nav className="bottom-nav" aria-label="主导航">
      {items.map((item) => (
        <NavLink
          key={item.to}
          to={item.to}
          end={item.end}
          className={({ isActive }) => (isActive ? 'nav-item active' : 'nav-item')}
        >
          {item.label}
        </NavLink>
      ))}
    </nav>
  )
}
