import type { Finding } from '@/entities/issue'
import { CopyButton } from '@/shared/ui'
import { buildFixPrompt } from '../model/prompt'

export function CopyFixPromptButton({ finding }: { finding: Finding }) {
  return <CopyButton text={buildFixPrompt(finding)} label="Copy fix prompt" />
}
