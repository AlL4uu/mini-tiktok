import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import { useNavigate } from 'react-router-dom'
import { clearAuth, getToken, getUserId, setAuth } from '../lib/storage'

type AuthContextValue = {
  token: string | null
  userId: number | null
  isLoggedIn: boolean
  setSession: (token: string, userId: number) => void
  logout: () => void
  requireAuth: (redirectTo?: string) => boolean
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const navigate = useNavigate()
  const [token, setToken] = useState<string | null>(() => getToken())
  const [userId, setUserId] = useState<number | null>(() => getUserId())

  const setSession = useCallback((nextToken: string, nextUserId: number) => {
    setAuth(nextToken, nextUserId)
    setToken(nextToken)
    setUserId(nextUserId)
  }, [])

  const logout = useCallback(() => {
    clearAuth()
    setToken(null)
    setUserId(null)
  }, [])

  const requireAuth = useCallback(
    (redirectTo?: string) => {
      if (token) return true
      const from = redirectTo || `${window.location.pathname}${window.location.search}`
      navigate('/login', { state: { from } })
      return false
    },
    [navigate, token],
  )

  const value = useMemo(
    () => ({
      token,
      userId,
      isLoggedIn: Boolean(token),
      setSession,
      logout,
      requireAuth,
    }),
    [token, userId, setSession, logout, requireAuth],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
