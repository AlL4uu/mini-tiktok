import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api } from '../api/endpoints'
import { handleApiError } from '../api/client'
import { useAuth } from '../auth/AuthContext'
import { Avatar } from '../components/Avatar'
import type { User } from '../types/api'

export function RelationPage({ mode }: { mode: 'follow' | 'follower' }) {
  const { userId } = useParams()
  const targetId = Number(userId)
  const { userId: meId, requireAuth } = useAuth()
  const [list, setList] = useState<User[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    if (!targetId || Number.isNaN(targetId)) return
    let cancelled = false
    setLoading(true)
    const req = mode === 'follow' ? api.followList(targetId) : api.followerList(targetId)
    req
      .then((data) => {
        if (!cancelled) setList(data)
      })
      .catch((err) => handleApiError(err))
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [mode, targetId])

  async function toggle(user: User) {
    if (!requireAuth()) return
    if (meId === user.id) return
    const next = !user.is_follow
    setList((prev) =>
      prev.map((u) =>
        u.id === user.id
          ? {
              ...u,
              is_follow: next,
              follower_count: Math.max(0, u.follower_count + (next ? 1 : -1)),
            }
          : u,
      ),
    )
    try {
      await api.relationAction(user.id, next ? 1 : 2)
    } catch (err) {
      setList((prev) => prev.map((u) => (u.id === user.id ? user : u)))
      handleApiError(err, () => requireAuth())
    }
  }

  return (
    <div className="page">
      <header className="page-head">
        <Link to={`/user/${targetId}`} className="text-link">
          ← 返回主页
        </Link>
        <h1>{mode === 'follow' ? '关注' : '粉丝'}</h1>
      </header>

      {loading && <p className="muted">加载中…</p>}
      {!loading && list.length === 0 && <p className="muted">暂无用户</p>}

      <div className="user-list">
        {list.map((user) => (
          <div className="user-row" key={user.id}>
            <Link to={`/user/${user.id}`} className="user-row-main">
              <Avatar name={user.username} src={user.avatar} size={44} />
              <div>
                <strong>@{user.username}</strong>
                <p className="muted">{user.follower_count} 粉丝</p>
              </div>
            </Link>
            {meId !== user.id && (
              <button
                className={user.is_follow ? 'primary-btn followed' : 'primary-btn'}
                onClick={() => void toggle(user)}
              >
                {user.is_follow ? '已关注' : '关注'}
              </button>
            )}
          </div>
        ))}
      </div>
    </div>
  )
}
