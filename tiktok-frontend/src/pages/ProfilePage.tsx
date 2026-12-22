import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { Swiper, SwiperSlide } from 'swiper/react'
import type { Swiper as SwiperType } from 'swiper'
import { api } from '../api/endpoints'
import { handleApiError } from '../api/client'
import { useAuth } from '../auth/AuthContext'
import { Avatar } from '../components/Avatar'
import { VideoCover } from '../components/VideoCover'
import { VideoSlide } from '../components/VideoSlide'
import { formatCount } from '../lib/format'
import { toast } from '../lib/toast'
import type { User, Video } from '../types/api'
import 'swiper/css'

type Tab = 'works' | 'likes'

export function ProfilePage() {
  const { userId: routeUserId } = useParams()
  const { userId: meId, isLoggedIn, requireAuth, logout } = useAuth()
  const navigate = useNavigate()

  const isMeRoute = !routeUserId
  const targetId = isMeRoute ? meId : Number(routeUserId)

  const [user, setUser] = useState<User | null>(null)
  const [tab, setTab] = useState<Tab>('works')
  const [videos, setVideos] = useState<Video[]>([])
  const [listLoading, setListLoading] = useState(true)
  const [playerIndex, setPlayerIndex] = useState<number | null>(null)
  const [activeIndex, setActiveIndex] = useState(0)
  const [avatarUploading, setAvatarUploading] = useState(false)
  const avatarInputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (isMeRoute && !requireAuth('/me')) return
    if (!targetId || Number.isNaN(targetId)) return

    let cancelled = false

    // 资料与列表分开拉：资料先出，避免整页被「加载中」顶抖动
    api
      .getUserInfo(isMeRoute ? undefined : targetId)
      .then((info) => {
        if (!cancelled) setUser(info)
      })
      .catch((err) => handleApiError(err, () => requireAuth('/me')))

    return () => {
      cancelled = true
    }
  }, [isMeRoute, requireAuth, targetId])

  useEffect(() => {
    if (isMeRoute && !requireAuth('/me')) return
    if (!targetId || Number.isNaN(targetId)) return

    let cancelled = false
    setListLoading(true)
    setVideos([])

    const req = tab === 'works' ? api.publishList(targetId) : api.favoriteList(targetId)
    req
      .then((list) => {
        if (!cancelled) setVideos(list)
      })
      .catch((err) => {
        if (!cancelled) {
          setVideos([])
          handleApiError(err, () => requireAuth('/me'))
        }
      })
      .finally(() => {
        if (!cancelled) setListLoading(false)
      })

    return () => {
      cancelled = true
    }
  }, [isMeRoute, requireAuth, tab, targetId])

  async function toggleFollow() {
    if (!user || !requireAuth()) return
    if (meId === user.id) return
    const next = !user.is_follow
    const prev = user
    setUser({
      ...user,
      is_follow: next,
      follower_count: Math.max(0, user.follower_count + (next ? 1 : -1)),
    })
    try {
      await api.relationAction(user.id, next ? 1 : 2)
    } catch (err) {
      setUser(prev)
      handleApiError(err, () => requireAuth())
    }
  }

  async function onAvatarSelected(file: File | undefined) {
    if (!file || !requireAuth('/me')) return
    const okType =
      file.type === 'image/jpeg' ||
      file.type === 'image/png' ||
      /\.(jpe?g|png)$/i.test(file.name)
    if (!okType || file.size <= 0 || file.size > 2 * 1024 * 1024) {
      toast('头像须为 JPG/PNG 且不超过 2MB')
      return
    }
    setAvatarUploading(true)
    try {
      const data = await api.updateAvatar(file)
      setUser((prev) => (prev ? { ...prev, avatar: data.avatar_url } : prev))
      toast('头像已更新')
    } catch (err) {
      handleApiError(err, () => requireAuth('/me'))
    } finally {
      setAvatarUploading(false)
      if (avatarInputRef.current) avatarInputRef.current.value = ''
    }
  }

  function openPlayer(index: number) {
    setActiveIndex(index)
    setPlayerIndex(index)
  }

  function closePlayer() {
    setPlayerIndex(null)
  }

  function patchVideo(next: Video) {
    setVideos((prev) => prev.map((v) => (v.id === next.id ? next : v)))
  }

  return (
    <div className="page profile-page">
      <header className="page-head profile-head">
        <div>
          <h1>{isMeRoute ? '我的主页' : '主页'}</h1>
        </div>
        {isMeRoute && isLoggedIn && (
          <button
            className="ghost-btn"
            onClick={() => {
              logout()
              navigate('/login')
            }}
          >
            退出
          </button>
        )}
      </header>

      {user && (
        <section className="profile-card">
          {isMeRoute ? (
            <button
              type="button"
              className="avatar-edit"
              disabled={avatarUploading}
              aria-label="更换头像"
              onClick={() => avatarInputRef.current?.click()}
            >
              <Avatar name={user.username} src={user.avatar} size={72} />
              <span className="avatar-edit-tip">{avatarUploading ? '上传中' : '换头像'}</span>
              <input
                ref={avatarInputRef}
                type="file"
                accept="image/jpeg,image/png,.jpg,.jpeg,.png"
                hidden
                onChange={(e) => void onAvatarSelected(e.target.files?.[0])}
              />
            </button>
          ) : (
            <Avatar name={user.username} src={user.avatar} size={72} />
          )}
          <div>
            <h2>@{user.username}</h2>
            <div className="stat-row">
              <Link to={`/user/${user.id}/follow`}>
                <strong>{formatCount(user.follow_count)}</strong>
                <span>关注</span>
              </Link>
              <Link to={`/user/${user.id}/follower`}>
                <strong>{formatCount(user.follower_count)}</strong>
                <span>粉丝</span>
              </Link>
              <div>
                <strong>{formatCount(user.total_favorited)}</strong>
                <span>获赞</span>
              </div>
            </div>
            {meId !== user.id && (
              <button
                className={user.is_follow ? 'primary-btn followed' : 'primary-btn'}
                onClick={() => void toggleFollow()}
              >
                {user.is_follow ? '已关注' : '关注'}
              </button>
            )}
          </div>
        </section>
      )}

      <div className="tab-row">
        <button
          className={tab === 'works' ? 'tab active' : 'tab'}
          onClick={() => setTab('works')}
        >
          作品
        </button>
        <button
          className={tab === 'likes' ? 'tab active' : 'tab'}
          onClick={() => setTab('likes')}
        >
          喜欢
        </button>
      </div>

      <div className="video-grid">
        {listLoading ? (
          <p className="muted">加载中…</p>
        ) : videos.length === 0 ? (
          <p className="muted">暂无内容</p>
        ) : (
          videos.map((v, index) => (
            <button
              type="button"
              className="grid-item"
              key={v.id}
              title={v.title}
              onClick={() => openPlayer(index)}
            >
              <VideoCover playUrl={v.play_url} coverUrl={v.cover_url} title={v.title} />
              <span>{formatCount(v.favorite_count)} 赞</span>
            </button>
          ))
        )}
      </div>

      {playerIndex !== null && videos.length > 0 && (
        <div className="profile-player">
          <button type="button" className="profile-player-close" onClick={closePlayer}>
            关闭
          </button>
          <Swiper
            key={playerIndex}
            className="feed-swiper"
            direction="vertical"
            slidesPerView={1}
            initialSlide={playerIndex}
            resistanceRatio={0.6}
            onSlideChange={(swiper: SwiperType) => setActiveIndex(swiper.activeIndex)}
          >
            {videos.map((video, index) => (
              <SwiperSlide key={video.id}>
                <VideoSlide
                  video={video}
                  active={index === activeIndex}
                  keepMedia={Math.abs(index - activeIndex) <= 1}
                  onVideoChange={patchVideo}
                />
              </SwiperSlide>
            ))}
          </Swiper>
        </div>
      )}
    </div>
  )
}
