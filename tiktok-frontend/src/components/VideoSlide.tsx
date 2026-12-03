import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api/endpoints'
import { handleApiError } from '../api/client'
import { useAuth } from '../auth/AuthContext'
import { formatCount } from '../lib/format'
import type { Video } from '../types/api'
import { Avatar } from './Avatar'
import { CommentDrawer } from './CommentDrawer'

type Props = {
  video: Video
  active: boolean
  /** 仅邻近 slide 持有解码器；远离时必须释放，否则刷久会黑屏/闪退 */
  keepMedia: boolean
  onVideoChange: (video: Video) => void
}

function isImageUrl(url: string) {
  return /\.(png|jpe?g|webp|gif|avif)(\?|$)/i.test(url) || url.startsWith('data:image/')
}

function releaseMedia(el: HTMLVideoElement) {
  el.pause()
  el.removeAttribute('src')
  el.load()
}

export function VideoSlide({ video, active, keepMedia, onVideoChange }: Props) {
  const mediaRef = useRef<HTMLVideoElement>(null)
  const { userId, requireAuth } = useAuth()
  const [paused, setPaused] = useState(false)
  const [commentsOpen, setCommentsOpen] = useState(false)
  const lastTap = useRef(0)
  const asImage = isImageUrl(video.play_url) || Boolean(video.cover_url && !video.play_url)
  const mediaSrc = asImage ? video.cover_url || video.play_url : video.play_url

  useEffect(() => {
    setPaused(false)
  }, [video.id, active])

  useEffect(() => {
    const el = mediaRef.current
    if (!el || asImage) return

    if (!keepMedia) {
      if (el.getAttribute('src')) releaseMedia(el)
      return
    }

    if (el.getAttribute('src') !== video.play_url) {
      el.src = video.play_url
      el.load()
    }

    if (!(active && !paused)) {
      el.pause()
      return
    }

    let cancelled = false
    el.muted = true

    const tryPlay = () => {
      if (cancelled) return
      void el.play().catch((err: DOMException) => {
        // load()/切页会打断 play，不算用户暂停
        if (cancelled || err?.name === 'AbortError') return
        setPaused(true)
      })
    }

    // 刚挂上 src 时 readyState 还是 0，立刻 play 会失败并被标成暂停
    if (el.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA) {
      tryPlay()
    } else {
      el.addEventListener('loadeddata', tryPlay)
    }

    return () => {
      cancelled = true
      el.removeEventListener('loadeddata', tryPlay)
    }
  }, [active, keepMedia, paused, video.id, video.play_url, asImage])

  useEffect(() => {
    const el = mediaRef.current
    return () => {
      if (el && !asImage) releaseMedia(el)
    }
  }, [asImage])

  async function toggleFavorite() {
    if (!requireAuth()) return
    const nextFavorite = !video.is_favorite
    const action: 1 | 2 = nextFavorite ? 1 : 2
    const prev = video
    onVideoChange({
      ...video,
      is_favorite: nextFavorite,
      favorite_count: Math.max(0, video.favorite_count + (nextFavorite ? 1 : -1)),
    })
    try {
      await api.favoriteAction(video.id, action)
    } catch (err) {
      onVideoChange(prev)
      handleApiError(err, () => requireAuth())
    }
  }

  async function toggleFollow() {
    if (!requireAuth()) return
    if (userId === video.author.id) return
    const nextFollow = !video.author.is_follow
    const action: 1 | 2 = nextFollow ? 1 : 2
    const prev = video
    onVideoChange({
      ...video,
      author: {
        ...video.author,
        is_follow: nextFollow,
        follower_count: Math.max(0, video.author.follower_count + (nextFollow ? 1 : -1)),
      },
    })
    try {
      await api.relationAction(video.author.id, action)
    } catch (err) {
      onVideoChange(prev)
      handleApiError(err, () => requireAuth())
    }
  }

  function onTap() {
    const now = Date.now()
    if (now - lastTap.current < 280) {
      if (!video.is_favorite) void toggleFavorite()
      lastTap.current = 0
      return
    }
    lastTap.current = now
    window.setTimeout(() => {
      if (Date.now() - lastTap.current >= 280) {
        setPaused((p) => !p)
      }
    }, 280)
  }

  return (
    <div className="video-slide">
      {asImage ? (
        <img
          className="video-player feed-still"
          src={mediaSrc}
          alt={video.title}
          draggable={false}
          onClick={onTap}
        />
      ) : (
        <video
          ref={mediaRef}
          className="video-player"
          poster={video.cover_url || undefined}
          loop
          playsInline
          muted
          preload={active ? 'auto' : 'metadata'}
          onClick={onTap}
        />
      )}

      {(!active || paused) && (
        <div className="play-hint" onClick={onTap}>
          {paused ? <span className="play-icon" aria-label="播放" /> : null}
        </div>
      )}

      <div className="video-overlay">
        <div className="video-meta">
          <Link to={`/user/${video.author.id}`} className="author-link">
            @{video.author.username}
          </Link>
          <p className="video-title">{video.title}</p>
        </div>

        <div className="action-rail">
          <div className="action-avatar-wrap">
            <Link to={`/user/${video.author.id}`}>
              <Avatar name={video.author.username} src={video.author.avatar} size={48} />
            </Link>
            {userId !== video.author.id && (
              <button
                className={video.author.is_follow ? 'follow-btn followed' : 'follow-btn'}
                onClick={() => void toggleFollow()}
                aria-label={video.author.is_follow ? '取消关注' : '关注'}
              >
                {video.author.is_follow ? '✓' : '+'}
              </button>
            )}
          </div>

          <button className="action-btn" onClick={() => void toggleFavorite()}>
            <span className={video.is_favorite ? 'heart on' : 'heart'}>♥</span>
            <em>{formatCount(video.favorite_count)}</em>
          </button>

          <button className="action-btn" onClick={() => setCommentsOpen(true)}>
            <span className="bubble">◎</span>
            <em>{formatCount(video.comment_count)}</em>
          </button>
        </div>
      </div>

      <CommentDrawer
        videoId={video.id}
        open={commentsOpen}
        onClose={() => setCommentsOpen(false)}
        onCountChange={(delta) =>
          onVideoChange({
            ...video,
            comment_count: Math.max(0, video.comment_count + delta),
          })
        }
      />
    </div>
  )
}
