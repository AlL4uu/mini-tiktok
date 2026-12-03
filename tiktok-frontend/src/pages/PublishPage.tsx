import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { api } from '../api/endpoints'
import { handleApiError } from '../api/client'
import { useAuth } from '../auth/AuthContext'
import { toast } from '../lib/toast'

const MAX_BYTES = 50 * 1024 * 1024

export function PublishPage() {
  const { requireAuth } = useAuth()
  const navigate = useNavigate()
  const [file, setFile] = useState<File | null>(null)
  const [title, setTitle] = useState('')
  const [preview, setPreview] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    requireAuth('/publish')
  }, [requireAuth])

  useEffect(() => {
    if (!file) {
      setPreview(null)
      return
    }
    const url = URL.createObjectURL(file)
    setPreview(url)
    return () => URL.revokeObjectURL(url)
  }, [file])

  function onPick(next: File | null) {
    if (!next) {
      setFile(null)
      return
    }
    const okType = next.type.includes('mp4') || next.name.toLowerCase().endsWith('.mp4')
    if (!okType) {
      toast('仅支持 MP4')
      return
    }
    if (next.size > MAX_BYTES) {
      toast('视频不能超过 50MB')
      return
    }
    setFile(next)
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (!requireAuth('/publish')) return
    if (!file) {
      toast('请选择视频')
      return
    }
    const t = title.trim()
    if (!t || t.length > 140) {
      toast('标题需为 1~140 字')
      return
    }
    setSubmitting(true)
    try {
      await api.publish(file, t)
      toast('投稿成功')
      navigate('/')
    } catch (err) {
      handleApiError(err, () => requireAuth('/publish'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="page publish-page">
      <header className="page-head">
        <h1>投稿</h1>
        <p className="muted">上传 MP4，封面由后端自动抽帧</p>
      </header>

      <form className="publish-form" onSubmit={onSubmit}>
        <label className="file-drop">
          <input
            type="file"
            accept="video/mp4,.mp4"
            onChange={(e) => onPick(e.target.files?.[0] ?? null)}
          />
          {preview ? (
            <video src={preview} className="publish-preview" controls playsInline />
          ) : (
            <span>点击选择 MP4（≤50MB）</span>
          )}
        </label>

        <label>
          标题
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            maxLength={140}
            placeholder="这一刻想说点什么"
            required
          />
        </label>

        <button className="primary-btn wide" disabled={submitting}>
          {submitting ? '上传中…' : '发布'}
        </button>
      </form>
    </div>
  )
}
