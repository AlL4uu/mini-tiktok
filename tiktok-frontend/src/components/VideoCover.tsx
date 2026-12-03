import { useEffect, useRef } from 'react'

type Props = {
  playUrl: string
  coverUrl: string
  title: string
}

function isImageUrl(url: string) {
  return /\.(png|jpe?g|webp|gif|avif)(\?|$)/i.test(url) || url.startsWith('data:image/')
}

function releaseMedia(el: HTMLVideoElement) {
  el.pause()
  el.removeAttribute('src')
  el.load()
}

/** 有封面用图；无封面时仅在进入视口才挂 video src，离开即释放，避免网格堆解码器 */
export function VideoCover({ playUrl, coverUrl, title }: Props) {
  const videoRef = useRef<HTMLVideoElement>(null)
  const src = coverUrl || (isImageUrl(playUrl) ? playUrl : '')

  useEffect(() => {
    if (src) return
    const el = videoRef.current
    if (!el || !playUrl) return

    const io = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) {
          if (el.getAttribute('src') !== playUrl) {
            el.src = playUrl
            el.load()
          }
        } else if (el.getAttribute('src')) {
          releaseMedia(el)
        }
      },
      { rootMargin: '120px' },
    )
    io.observe(el)
    return () => {
      io.disconnect()
      releaseMedia(el)
    }
  }, [src, playUrl])

  if (src) {
    return <img className="video-cover" src={src} alt={title} loading="lazy" />
  }

  return (
    <video
      ref={videoRef}
      className="video-cover"
      muted
      playsInline
      preload="metadata"
      aria-label={title}
    />
  )
}
