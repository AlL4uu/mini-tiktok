import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Swiper, SwiperSlide } from 'swiper/react'
import { Virtual } from 'swiper/modules'
import type { Swiper as SwiperType } from 'swiper'
import { api } from '../api/endpoints'
import { handleApiError } from '../api/client'
import { useAuth } from '../auth/AuthContext'
import { Avatar } from '../components/Avatar'
import { HighlightText, stripHighlight } from '../components/HighlightText'
import { VideoCover } from '../components/VideoCover'
import { VideoSlide } from '../components/VideoSlide'
import { formatCount } from '../lib/format'
import type { User, Video } from '../types/api'
import 'swiper/css'

type Tab = 'all' | 'user' | 'video'
type PlayerSource = 'search' | 'hot'

const SUGGESTIONS = ['Agent', 'Token', 'nova', 'pixel', '上下文', '函数']
const PAGE_SIZE = 10

export function SearchPage() {
  const navigate = useNavigate()
  const { userId: meId, requireAuth } = useAuth()
  const inputRef = useRef<HTMLInputElement>(null)

  const [draft, setDraft] = useState('')
  const [query, setQuery] = useState('')
  const [tab, setTab] = useState<Tab>('all')
  const [users, setUsers] = useState<User[]>([])
  const [videos, setVideos] = useState<Video[]>([])
  const [hotList, setHotList] = useState<Video[]>([])
  const [hotLoading, setHotLoading] = useState(true)
  const [loading, setLoading] = useState(false)
  const [playerSource, setPlayerSource] = useState<PlayerSource>('search')
  const [playerIndex, setPlayerIndex] = useState<number | null>(null)
  const [activeIndex, setActiveIndex] = useState(0)

  useEffect(() => {
    inputRef.current?.focus()
  }, [])

  useEffect(() => {
    let cancelled = false
    setHotLoading(true)
    api
      .hotRank(10)
      .then((list) => {
        if (!cancelled) setHotList(list)
      })
      .catch((err) => {
        if (!cancelled) {
          setHotList([])
          handleApiError(err)
        }
      })
      .finally(() => {
        if (!cancelled) setHotLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    const q = query.trim()
    if (!q) {
      setUsers([])
      setVideos([])
      setLoading(false)
      return
    }

    let cancelled = false
    setLoading(true)

    const run = async () => {
      try {
        if (tab === 'all') {
          const [u, v] = await Promise.all([
            api.searchUsers(q, 1, PAGE_SIZE),
            api.searchVideos(q, 1, PAGE_SIZE),
          ])
          if (cancelled) return
          setUsers(u.user_list)
          setVideos(v.video_list)
          return
        }
        if (tab === 'user') {
          const u = await api.searchUsers(q, 1, PAGE_SIZE)
          if (cancelled) return
          setUsers(u.user_list)
          setVideos([])
          return
        }
        const v = await api.searchVideos(q, 1, PAGE_SIZE)
        if (cancelled) return
        setUsers([])
        setVideos(v.video_list)
      } catch (err) {
        if (!cancelled) {
          setUsers([])
          setVideos([])
          handleApiError(err)
        }
      } finally {
        if (!cancelled) setLoading(false)
      }
    }

    void run()
    return () => {
      cancelled = true
    }
  }, [query, tab])

  function submitSearch(raw: string) {
    const next = raw.trim()
    setDraft(next)
    setQuery(next)
    setTab('all')
    setPlayerIndex(null)
  }

  async function toggleFollow(user: User) {
    if (!requireAuth()) return
    if (meId === user.id) return
    const next = !user.is_follow
    setUsers((prev) =>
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
      setUsers((prev) => prev.map((u) => (u.id === user.id ? user : u)))
      handleApiError(err, () => requireAuth())
    }
  }

  const showUsers = tab === 'all' || tab === 'user'
  const showVideos = tab === 'all' || tab === 'video'
  const hasQuery = query.trim().length > 0
  const empty =
    hasQuery && !loading && users.length === 0 && videos.length === 0
  const playerVideos =
    playerSource === 'hot'
      ? hotList
      : videos.map((v) => ({ ...v, title: stripHighlight(v.title) }))

  function openPlayer(source: PlayerSource, index: number) {
    setPlayerSource(source)
    setActiveIndex(index)
    setPlayerIndex(index)
  }

  function patchVideo(next: Video) {
    if (playerSource === 'hot') {
      setHotList((prev) => prev.map((v) => (v.id === next.id ? next : v)))
      return
    }
    setVideos((prev) =>
      prev.map((v) =>
        v.id === next.id
          ? {
              ...next,
              // 列表里可能仍带高亮标题，保留原高亮文案
              title: v.title.includes('<em>') ? v.title : next.title,
            }
          : v,
      ),
    )
  }

  return (
    <div className="page search-page">
      <header className="search-head">
        <button
          type="button"
          className="search-back"
          aria-label="返回"
          onClick={() => navigate('/')}
        >
          ←
        </button>
        <form
          className="search-bar"
          onSubmit={(e) => {
            e.preventDefault()
            submitSearch(draft)
          }}
        >
          <div className="search-field">
            <input
              ref={inputRef}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              placeholder="搜用户或视频"
              aria-label="搜索"
              enterKeyHint="search"
            />
            {draft && (
              <button
                type="button"
                className="search-clear"
                aria-label="清空"
                onClick={() => {
                  setDraft('')
                  setQuery('')
                  setUsers([])
                  setVideos([])
                  inputRef.current?.focus()
                }}
              >
                ×
              </button>
            )}
          </div>
          <button type="submit" className="search-submit">
            搜索
          </button>
        </form>
      </header>

      {!hasQuery && (
        <section className="search-idle">
          <p className="search-idle-label">猜你想搜</p>
          <div className="search-chips">
            {SUGGESTIONS.map((word) => (
              <button
                key={word}
                type="button"
                className="search-chip"
                onClick={() => submitSearch(word)}
              >
                {word}
              </button>
            ))}
          </div>

          <div className="hot-rank">
            <div className="hot-rank-head">
              <h2>热度榜</h2>
              <span className="muted">按互动热度</span>
            </div>
            {hotLoading && <p className="muted">加载中…</p>}
            {!hotLoading && hotList.length === 0 && (
              <p className="muted">暂无热榜内容</p>
            )}
            <ol className="hot-rank-list">
              {hotList.map((video, index) => (
                <li key={video.id}>
                  <button
                    type="button"
                    className="hot-rank-row"
                    onClick={() => openPlayer('hot', index)}
                  >
                    <em className={index < 3 ? 'hot-rank-idx top' : 'hot-rank-idx'}>
                      {index + 1}
                    </em>
                    <span className="hot-rank-cover">
                      <VideoCover
                        playUrl={video.play_url}
                        coverUrl={video.cover_url}
                        title={video.title}
                      />
                    </span>
                    <span className="hot-rank-main">
                      <strong>{video.title}</strong>
                      <span className="muted">
                        @{video.author.username} · {formatCount(video.favorite_count)} 赞
                      </span>
                    </span>
                  </button>
                </li>
              ))}
            </ol>
          </div>
        </section>
      )}

      {hasQuery && (
        <>
          <div className="tab-row search-tabs">
            <button
              className={tab === 'all' ? 'tab active' : 'tab'}
              onClick={() => setTab('all')}
            >
              全部
            </button>
            <button
              className={tab === 'user' ? 'tab active' : 'tab'}
              onClick={() => setTab('user')}
            >
              用户
            </button>
            <button
              className={tab === 'video' ? 'tab active' : 'tab'}
              onClick={() => setTab('video')}
            >
              视频
            </button>
          </div>

          {loading && <p className="muted">搜索中…</p>}
          {empty && <p className="muted">没有相关结果</p>}

          {showUsers && users.length > 0 && (
            <section className="search-section">
              {tab === 'all' && <h2 className="search-section-title">用户</h2>}
              <div className="user-list">
                {users.map((user) => (
                  <div className="user-row" key={user.id}>
                    <Link to={`/user/${user.id}`} className="user-row-main">
                      <Avatar name={user.username} src={user.avatar} size={44} />
                      <div>
                        <strong>@{user.username}</strong>
                        <p className="muted">{formatCount(user.follower_count)} 粉丝</p>
                      </div>
                    </Link>
                    {meId !== user.id && (
                      <button
                        className={user.is_follow ? 'primary-btn followed' : 'primary-btn'}
                        onClick={() => void toggleFollow(user)}
                      >
                        {user.is_follow ? '已关注' : '关注'}
                      </button>
                    )}
                  </div>
                ))}
              </div>
            </section>
          )}

          {showVideos && videos.length > 0 && (
            <section className="search-section">
              {tab === 'all' && <h2 className="search-section-title">视频</h2>}
              <div className="video-grid">
                {videos.map((v, index) => (
                  <button
                    type="button"
                    className="grid-item search-grid-item"
                    key={v.id}
                    title={stripHighlight(v.title)}
                    onClick={() => openPlayer('search', index)}
                  >
                    <VideoCover
                      playUrl={v.play_url}
                      coverUrl={v.cover_url}
                      title={stripHighlight(v.title)}
                    />
                    <span className="search-grid-meta">
                      {formatCount(v.favorite_count)} 赞
                    </span>
                    <em className="search-grid-title">
                      <HighlightText text={v.title} />
                    </em>
                  </button>
                ))}
              </div>
            </section>
          )}
        </>
      )}

      {playerIndex !== null && playerVideos.length > 0 && (
        <div className="profile-player">
          <button type="button" className="profile-player-close" onClick={() => setPlayerIndex(null)}>
            关闭
          </button>
          <Swiper
            key={`${playerSource}-${playerIndex}`}
            className="feed-swiper"
            modules={[Virtual]}
            virtual
            direction="vertical"
            slidesPerView={1}
            initialSlide={playerIndex}
            resistanceRatio={0.6}
            onSlideChange={(swiper: SwiperType) => setActiveIndex(swiper.activeIndex)}
          >
            {playerVideos.map((video, index) => (
              <SwiperSlide key={video.id} virtualIndex={index}>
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
