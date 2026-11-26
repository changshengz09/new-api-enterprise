import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { BillDetailView } from '@/features/enterprise-bills/components/bill-detail-view'
import { billStatusMeta } from '@/features/enterprise-bills/lib'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { getEnterpriseSelfBill } from '../api'

interface Props {
  billId: number | null
  onOpenChange: (open: boolean) => void
}

/** 自助端账单详情：只读展示，不提供导出与回款等管理操作。 */
export function SelfBillDetailSheet(props: Props) {
  const { t } = useTranslation()

  const query = useQuery({
    queryKey: ['enterprise-self-bill', props.billId],
    enabled: !!props.billId,
    queryFn: async () => {
      const result = requireServerSuccess(
        await getEnterpriseSelfBill(props.billId as number)
      )
      return result.data ?? null
    },
  })

  const detail = query.data
  const status = billStatusMeta(detail?.statement.status || 'draft')

  return (
    <Sheet open={!!props.billId} onOpenChange={props.onOpenChange}>
      <SheetContent side='right' className='flex w-full flex-col sm:max-w-2xl'>
        <SheetHeader>
          <SheetTitle className='flex items-center gap-2'>
            <span className='font-mono'>
              {detail?.statement.statement_no || '-'}
            </span>
            <span
              className={cn(
                'inline-flex h-5 items-center rounded-full border px-2 text-xs font-medium',
                status.className
              )}
            >
              {status.label}
            </span>
          </SheetTitle>
          <SheetDescription>
            {t('Amounts are recorded in the base currency.')}
          </SheetDescription>
        </SheetHeader>

        <div className='flex-1 space-y-5 overflow-y-auto px-4 pb-4'>
          {!detail ? (
            <div className='text-muted-foreground flex h-40 items-center justify-center text-sm'>
              {t('Loading...')}
            </div>
          ) : (
            <BillDetailView detail={detail} showEnterprise={false} />
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
