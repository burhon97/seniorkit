import source from '@docs/quick-start.md?raw'
import { getEnv } from '@/shared/config'
import { Markdown } from '@/shared/ui'

/** docs/quick-start.md, bundled at build time, with this deployment's API URL filled in. */
export function QuickStartPage() {
  return (
    <main id="main" className="sk-page">
      <title>Quick start · SeniorKit</title>
      <Markdown source={source.replaceAll('<API_URL>', getEnv().apiBaseUrl)} />
    </main>
  )
}
