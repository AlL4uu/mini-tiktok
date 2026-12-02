import { useEffect, useState } from 'react'
import { api } from '../api/endpoints'
import { ApiError, handleApiError } from '../api/client'
import { useAuth } from '../auth/AuthContext'
import type { Comment } from '../types/api'
import { Avatar } from './Avatar'

type Props = {
  videoId: number
  open: boolean
  onClose: () => void
  onCountChange: (delta: number) => void
}

export function CommentDrawer({ videoId, open, onClose, onCountChange }: Props) {
  const { userId, requireAuth } = useAuth()
  const [list, setList] = useState<Comment[]>([])
  const [text, setText] = useState('')
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!open) return
    let cancelled = false
    setLoading(true)
    api
      .commentList(videoId)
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
  }, [open, videoId])

  async function submit() {
    if (!requireAuth()) return
    const content = text.trim()
    if (!content) return
    try {
      const comment = await api.commentAction(videoId, 1, content)
      if (comment) {
        setList((prev) => [comment, ...prev])
        onCountChange(1)
      }
      setText('')
    } catch (err) {
      handleApiError(err, () => requireAuth())
    }
  }

  async function remove(commentId: number) {
    if (!requireAuth()) return
    try {
      await api.commentAction(videoId, 2, undefined, commentId)
      setList((prev) => prev.filter((c) => c.id !== commentId))
      onCountChange(-1)
    } catch (err) {
      if (err instanceof ApiError && err.code === 40301) {
        handleApiError(err)
        return
      }
      handleApiError(err, () => requireAuth())
    }
  }

  if (!open) return null

  return (
    <div className="drawer-root">
      <button className="drawer-mask" aria-label="关闭评论" onClick={onClose} />
      <div className="drawer-panel" role="dialog" aria-label="评论">
        <div className="drawer-head">
          <strong>{list.length} 条评论</strong>
          <button className="ghost-btn" onClick={onClose}>
            关闭
          </button>
        </div>
        <div className="drawer-body">
          {loading && <p className="muted">加载中…</p>}
          {!loading && list.length === 0 && <p className="muted">还没有评论，来抢沙发</p>}
          {list.map((item) => (
            <div className="comment-row" key={item.id}>
              <Avatar name={item.user.username} src={item.user.avatar} size={36} />
              <div className="comment-main">
                <div className="comment-meta">
                  <span>@{item.user.username}</span>
                  {userId === item.user.id && (
                    <button className="ghost-btn" onClick={() => remove(item.id)}>
                      删除
                    </button>
                  )}
                </div>
                <p>{item.content}</p>
              </div>
            </div>
          ))}
        </div>
        <div className="drawer-foot">
          <input
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="说点什么…"
            maxLength={500}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void submit()
            }}
          />
          <button className="primary-btn" onClick={() => void submit()}>
            发送
          </button>
        </div>
      </div>
    </div>
  )
}
