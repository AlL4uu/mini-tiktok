import { Fragment, type ReactNode } from 'react'

/** 渲染后端 ES 高亮标题（仅识别 <em>…</em>，其余当纯文本）。 */
export function HighlightText({ text }: { text: string }) {
  if (!text.includes('<em>')) {
    return <>{text}</>
  }

  const nodes: ReactNode[] = []
  const re = /<em>(.*?)<\/em>/g
  let last = 0
  let match: RegExpExecArray | null
  let key = 0
  while ((match = re.exec(text)) !== null) {
    if (match.index > last) {
      nodes.push(<Fragment key={key++}>{text.slice(last, match.index)}</Fragment>)
    }
    nodes.push(<em key={key++}>{match[1]}</em>)
    last = match.index + match[0].length
  }
  if (last < text.length) {
    nodes.push(<Fragment key={key++}>{text.slice(last)}</Fragment>)
  }
  return <>{nodes}</>
}

export function stripHighlight(text: string) {
  return text.replace(/<\/?em>/gi, '')
}
