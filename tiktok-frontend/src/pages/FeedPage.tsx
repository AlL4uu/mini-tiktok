import { useCallback, useEffect, useState } from 'react'
import { Swiper, SwiperSlide } from 'swiper/react'
import type { Swiper as SwiperType } from 'swiper'
import { api } from '../api/endpoints'
import { handleApiError } from '../api/client'
import { VideoSlide } from '../components/VideoSlide'
import type { Video } from '../types/api'
import 'swiper/css'

export function FeedPage() {
  const [videos, setVideos] = useState<Video[]>([])
  const [activeIndex, setActiveIndex] = useState(0)
  const [nextTime, setNextTime] = useState<number | undefined>(undefined)
  const [hasMore, setHasMore] = useState(true)
  const [loading, setLoading] = useState(false)

  const load = useCallback(
    async (cursor?: number, replace = false) => {
      if (loading) return
      setLoading(true)
      try {
        const data = await api.getFeed(cursor)
        setVideos((prev) => (replace ? data.video_list : [...prev, ...data.video_list]))
        setNextTime(data.next_time || undefined)
        setHasMore(data.video_list.length > 0 && data.next_time > 0)
      } catch (err) {
        // M1 尚未实现 Feed 时不打断：保持空态文案
        if (replace) setVideos([])
        else handleApiError(err)
      } finally {
        setLoading(false)
      }
    },
    [loading],
  )

  useEffect(() => {
    void load(undefined, true)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  function onSlideChange(swiper: SwiperType) {
    setActiveIndex(swiper.activeIndex)
    if (hasMore && swiper.activeIndex >= videos.length - 2) {
      void load(nextTime)
    }
  }

  function patchVideo(next: Video) {
    setVideos((prev) => prev.map((v) => (v.id === next.id ? next : v)))
  }

  return (
    <div className="feed-page">
      {videos.length === 0 && !loading && (
        <div className="empty-state">
          <p>还没有视频</p>
          <p className="muted">去投稿一条，或等后端 Feed 就绪</p>
        </div>
      )}

      {videos.length > 0 && (
        <Swiper
          className="feed-swiper"
          direction="vertical"
          slidesPerView={1}
          resistanceRatio={0.6}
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
