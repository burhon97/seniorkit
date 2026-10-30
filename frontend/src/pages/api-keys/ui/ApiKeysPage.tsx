import { Link } from 'react-router'
import { CreateApiKeyButton } from '@/features/create-api-key'
import { ApiKeyTable } from '@/widgets/api-key-table'
import { paths } from '@/shared/routes'
import { Card } from '@/shared/ui'

export function ApiKeysPage() {
  return (
    <main id="main" className="sk-page">
      <title>API keys · SeniorKit</title>
      <div className="sk-page__header">
        <h1>API keys</h1>
        <CreateApiKeyButton />
      </div>
      <Card>
        <p className="sk-muted">
          The CLI uses a key to upload audit reports, and can do nothing else with it. Store one with <code>seniorkit login</code>, or set{' '}
          <code>SENIORKIT_API_KEY</code> in CI. See the <Link to={paths.quickStart}>quick start</Link>.
        </p>
        <ApiKeyTable />
      </Card>
    </main>
  )
}
