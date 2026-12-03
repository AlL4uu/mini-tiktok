import { useEffect, useState } from 'react'
import { setToastListener } from '../lib/toast'

export function ToastHost() {
  const [message, setMessage] = useState<string | null>(null)

  useEffect(() => {
    let timer: number | undefined
    setToastListener((msg) => {
      setMessage(msg)
      window.clearTimeout(timer)
      timer = window.setTimeout(() => setMessage(null), 2200)
    })
    return () => {
      setToastListener(null)
      window.clearTimeout(timer)
    }
  }, [])

  if (!message) return null
  return <div className="toast">{message}</div>
}
