import { Landmark } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Card, CardContent } from '@/components/ui/card'

/** 未绑定企业后付账户时的空态卡片，授信页与账单页共用。 */
export function NoEnterpriseCard() {
  const { t } = useTranslation()

  return (
    <div className='p-6'>
      <Card>
        <CardContent className='flex flex-col items-center gap-2 py-14 text-center'>
          <Landmark className='text-muted-foreground size-8' />
          <div className='text-lg font-semibold'>
            {t('No enterprise credit account')}
          </div>
          <p className='text-muted-foreground max-w-md text-sm'>
            {t(
              'Your account is not bound to a postpaid enterprise. Contact your administrator if you expect credit billing.'
            )}
          </p>
        </CardContent>
      </Card>
    </div>
  )
}
