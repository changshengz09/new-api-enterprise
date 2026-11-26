import { createFileRoute, redirect, useParams } from '@tanstack/react-router'

import { EnterpriseDetail } from '@/features/enterprises/components/enterprise-detail'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

function EnterpriseDetailRoute() {
  const { enterpriseId } = useParams({
    from: '/_authenticated/enterprises/$enterpriseId',
  })
  return <EnterpriseDetail enterpriseId={Number(enterpriseId)} />
}

export const Route = createFileRoute(
  '/_authenticated/enterprises/$enterpriseId'
)({
  beforeLoad: () => {
    const { auth } = useAuthStore.getState()
    if (!auth.user || auth.user.role < ROLE.ADMIN) {
      throw redirect({ to: '/403' })
    }
  },
  component: EnterpriseDetailRoute,
})
