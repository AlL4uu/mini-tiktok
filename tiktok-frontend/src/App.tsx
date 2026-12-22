import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { AuthProvider } from './auth/AuthContext'
import { BottomNav } from './components/BottomNav'
import { ToastHost } from './components/ToastHost'
import { FeedPage } from './pages/FeedPage'
import { LoginPage } from './pages/LoginPage'
import { ProfilePage } from './pages/ProfilePage'
import { PublishPage } from './pages/PublishPage'
import { RelationPage } from './pages/RelationPage'
import { SearchPage } from './pages/SearchPage'

function Shell() {
  const location = useLocation()
  const hideNav = location.pathname === '/login' || location.pathname === '/search'

  return (
    <div className="app-frame">
      <div className={hideNav ? 'app-shell auth-shell' : 'app-shell'}>
        <main className="app-main">
          <Routes>
            <Route path="/" element={<FeedPage />} />
            <Route path="/search" element={<SearchPage />} />
            <Route path="/login" element={<LoginPage />} />
            <Route path="/publish" element={<PublishPage />} />
            <Route path="/me" element={<ProfilePage />} />
            <Route path="/user/:userId" element={<ProfilePage />} />
            <Route path="/user/:userId/follow" element={<RelationPage mode="follow" />} />
            <Route path="/user/:userId/follower" element={<RelationPage mode="follower" />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </main>
        {!hideNav && <BottomNav />}
        <ToastHost />
      </div>
    </div>
  )
}

export default function App() {
  return (
    <AuthProvider>
      <Shell />
    </AuthProvider>
  )
}
