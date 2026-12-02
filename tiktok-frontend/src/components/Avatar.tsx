type Props = {
  name: string
  src?: string
  size?: number
}

export function Avatar({ name, src, size = 44 }: Props) {
  const initial = (name || '?').slice(0, 1).toUpperCase()
  return (
    <div className="avatar" style={{ width: size, height: size }} aria-hidden>
      {src ? <img src={src} alt="" /> : <span>{initial}</span>}
    </div>
  )
}
