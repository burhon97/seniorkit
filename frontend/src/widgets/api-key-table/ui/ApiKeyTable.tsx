import { useQuery } from '@tanstack/react-query'
import { apiKeyQueries } from '@/entities/api-key'
import { RevokeApiKeyButton } from '@/features/revoke-api-key'
import { errorMessage } from '@/shared/api'
import { formatDate, formatRelative } from '@/shared/lib'
import { Alert, Button, Loading, Table } from '@/shared/ui'

export function ApiKeyTable() {
  const { data, error, isPending, refetch } = useQuery(apiKeyQueries.list())
  if (isPending) return <Loading label="Loading API keys…" />
  if (error) {
    return (
      <Alert tone="error" title="Could not load your API keys">
        <p>{errorMessage(error)}</p>
        <Button variant="secondary" onClick={() => void refetch()}>
          Try again
        </Button>
      </Alert>
    )
  }
  if (data.length === 0) {
    return <p className="sk-muted">No API keys yet. Create one to upload reports from the CLI.</p>
  }
  return (
    <Table caption="API keys" captionHidden>
      <thead>
        <tr>
          <th scope="col">Name</th>
          <th scope="col">Key</th>
          <th scope="col">Created</th>
          <th scope="col">Last used</th>
          <th scope="col">
            <span className="sk-visually-hidden">Actions</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {data.map((k) => (
          <tr key={k.id}>
            <th scope="row">{k.name}</th>
            <td>
              <code>{k.prefix}…</code>
            </td>
            <td>
              <time dateTime={k.createdAt}>{formatDate(k.createdAt)}</time>
            </td>
            <td>{k.lastUsedAt ? <time dateTime={k.lastUsedAt}>{formatRelative(k.lastUsedAt)}</time> : 'Never'}</td>
            <td>{k.revokedAt ? <span className="sk-muted">Revoked</span> : <RevokeApiKeyButton apiKey={k} />}</td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}
