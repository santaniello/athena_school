import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

// Markdown written by the model is untrusted: react-markdown never renders raw
// HTML, links are flattened to their text so nothing in it is clickable, and
// images are replaced by their alt text so showing it never calls a remote
// host (poisoned content could otherwise carry conversation data in a URL).
const SAFE_COMPONENTS = {
  a: ({ children }: { children?: React.ReactNode }) => <span>{children}</span>,
  img: ({ alt }: { alt?: string }) => <span>{alt}</span>,
}

function SafeMarkdown({ content }: { content: string }) {
  return (
    <ReactMarkdown remarkPlugins={[remarkGfm]} components={SAFE_COMPONENTS}>
      {content}
    </ReactMarkdown>
  )
}

export { SafeMarkdown }
