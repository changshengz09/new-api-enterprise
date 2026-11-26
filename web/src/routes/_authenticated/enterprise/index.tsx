import { createFileRoute } from '@tanstack/react-router'

import { EnterpriseSelf } from '@/features/enterprise'

export const Route = createFileRoute('/_authenticated/enterprise/')({
  component: EnterpriseSelf,
})
