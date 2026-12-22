import { useCallback, useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { Swiper, SwiperSlide } from 'swiper/react'
import type { Swiper as SwiperType } from 'swiper'
import { api } from '../api/endpoints'
import { handleApiError } from '../api/client'
import { useAuth } from '../auth/AuthContext'
import { FEED_REFRESH_DONE_EVENT, FEED_REFRESH_EVENT } from '../components/BottomNav'
import { VideoSlide } from '../components/VideoSlide'
import type { Video } from '../types/api'
import 'swiper/css'

type FeedChannel = 'follow' | 'recommend'

const CHANNELS: { id: FeedChannel; label: string }[] = [
  { id: 'follow', label: '关注' },
  { id: 'recommend', label: '推荐' },
]

export function FeedPage() {
  const { isLoggedIn, requireAuth } = useAuth()
  const [channel, setChannel] = useState<FeedChannel>('recommend')
  const [videos, setVideos] = useState<Video[]>([])
  const [activeIndex, setActiveIndex] = useState(0)
  const [nextTime, setNextTime] = useState<number | undefined>(undefined)
  const [hasMore, setHasMore] = useState(true)
  const [loading, setLoading] = useState(false)
  const loadingRef = useRef(false)
  const swiperRef = useRef<SwiperType | null>(null)

  const load = useCallback(
    async (cursor?: number, replace = false) => {
      if (loadingRef.current) return
      if (channel === 'follow' && !requireAuth('/')) return

      loadingRef.current = true
      setLoading(true)
      try {
        const data =
          channel === 'follow' ? await api.getFollowFeed(cursor) : await api.getFeed(cursor)
        setVideos((prev) => (replace ? data.video_list : [...prev, ...data.video_list]))
        setNextTime(data.next_time || undefined)
        setHasMore(data.video_list.length > 0 && data.next_time > 0)
      } catch (err) {
        if (replace) setVideos([])
        else handleApiError(err, () => requireAuth('/'))
      } finally {
        loadingRef.current = false
        setLoading(false)
      }
    },
    [channel, requireAuth],
  )

  useEffect(() => {
    loadingRef.current = false
    setActiveIndex(0)
    setVideos([])
    setNextTime(undefined)
    setHasMore(true)
    swiperRef.current?.slideTo(0, 0)
    void load(undefined, true)
  }, [channel, load])

  // 底栏双击首页：只替换数据，不清空列表，避免整页闪屏
  useEffect(() => {
    const onRefresh = async () => {
      loadingRef.current = false
      try {
        await load(undefined, true)
        setActiveIndex(0)
        swiperRef.current?.slideTo(0, 0)
      } finally {
        window.dispatchEvent(new Event(FEED_REFRESH_DONE_EVENT))
      }
    }
    window.addEventListener(FEED_REFRESH_EVENT, onRefresh)
    return () => window.removeEventListener(FEED_REFRESH_EVENT, onRefresh)
  }, [load])

  function onSlideChange(swiper: SwiperType) {
    setActiveIndex(swiper.activeIndex)
    if (hasMore && swiper.activeIndex >= videos.length - 2) {
      void load(nextTime)
    }
  }

  function patchVideo(next: Video) {
    setVideos((prev) => prev.map((v) => (v.id === next.id ? next : v)))
  }

  function onSelectChannel(next: FeedChannel) {
    if (next === 'follow' && !isLoggedIn) {
      requireAuth('/')
      return
    }
    setChannel(next)
  }

  const emptyHint =
    channel === 'follow'
      ? { title: '关注的人还没有作品', sub: '去关注创作者，这里会出现他们的新稿' }
      : { title: '还没有视频', sub: '去投稿一条，或稍后再试' }

  return (
    <div className="feed-page">
      <header className="feed-top">
        <div className="feed-tabs" role="tablist" aria-label="Feed 频道">
          {CHANNELS.map((item) => (
            <button
              key={item.id}
              type="button"
              role="tab"
              aria-selected={channel === item.id}
              className={channel === item.id ? 'feed-tab active' : 'feed-tab'}
              onClick={() => onSelectChannel(item.id)}
            >
              {item.label}
            </button>
          ))}
        </div>
        <Link to="/search" className="feed-search-btn" aria-label="搜索">
          <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden>
            <circle cx="11" cy="11" r="6.5" fill="none" stroke="currentColor" strokeWidth="2" />
            <path d="M16.2 16.2 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
          </svg>
        </Link>
      </header>

      {videos.length === 0 && !loading && (
        <div className="empty-state">
          <p>{emptyHint.title}</p>
          <p className="muted">{emptyHint.sub}</p>
        </div>
      )}

      {videos.length > 0 && (
        <Swiper
          key={channel}
          className="feed-swiper"
          direction="vertical"
          slidesPerView={1}
          resistanceRatio={0.6}
          onSwiper={(swiper) => {
            swiperRef.current = swiper
          }}
          onSlideChange={onSlideChange}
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
      )}
    </div>
  )
}
