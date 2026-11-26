import { createFileRoute } from '@tanstack/react-router'

import { EnterpriseSelfBills } from '@/features/enterprise/bills'

export const Route = createFileRoute('/_authenticated/enterprise/bills')({
  component: EnterpriseSelfBills,
})
