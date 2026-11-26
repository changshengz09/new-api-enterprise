import { useQuery } from '@tanstack/react-query'
import { Download, Loader2, Send, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { getBillingCurrencyLabel } from '@/lib/currency'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'
import { useSystemConfigStore } from '@/stores/system-config-store'

import {
  downloadBillExport,
  getBill,
  issueBill,
  registerBillPayment,
  voidBill,
} from '../api'
import {
  billStatusMeta,
  billingInputToCents,
  centsToBillingInput,
  formatCents,
  isPayable,
} from '../lib'
import type { BillingStatement } from '../types'
import { BillDetailView } from './bill-detail-view'

interface Props {
  billId: number | null
  onOpenChange: (open: boolean) => void
  onChanged: () => void
  onDelete: (statement: BillingStatement) => void
  isRoot: boolean
}

const paymentMethods = [
  { value: 'bank_transfer', label: 'Bank transfer' },
  { value: 'check', label: 'Check' },
  { value: 'other', label: 'Other' },
]

export function BillDetailSheet({
  billId,
  onOpenChange,
  onChanged,
  onDelete,
  isRoot,
}: Props) {
  const { t } = useTranslation()
  // 订阅展示配置：切换「货币与展示」后金额与回款币种需要立即重渲染。
  useSystemConfigStore((state) => state.config.currency)
  const billingCurrency = getBillingCurrencyLabel()
  const [payAmount, setPayAmount] = useState('')
  const [payMethod, setPayMethod] = useState('bank_transfer')
  const [payReference, setPayReference] = useState('')
  const [payRemark, setPayRemark] = useState('')
  const [voidReason, setVoidReason] = useState('')
  const [busy, setBusy] = useState(false)

  const query = useQuery({
    queryKey: ['enterprise-bill', billId],
    enabled: !!billId,
    queryFn: async () => {
      const result = requireServerSuccess(await getBill(billId as number))
      return result.data
    },
  })

  useEffect(() => {
    setPayAmount('')
    setPayReference('')
    setPayRemark('')
    setVoidReason('')
  }, [billId])

  const detail = query.data
  const statement = detail?.statement
  const status = billStatusMeta(statement?.status || 'draft')
  const periodEnded = !!statement && statement.period_end * 1000 <= Date.now()
  const unpaidCents = statement
    ? Math.max(statement.total_amount_cents - statement.paid_amount_cents, 0)
    : 0

  const run = async (
    fn: () => Promise<{ success: boolean; message?: string }>
  ) => {
    setBusy(true)
    try {
      const res = await fn()
      if (res.success) {
        toast.success(t('Operation succeeded'))
        await query.refetch()
        onChanged()
      } else {
        handleServerError(res)
      }
    } catch (error) {
      handleServerError(error)
    } finally {
      setBusy(false)
    }
  }

  const submitPayment = () => {
    if (!billId) return
    const amount = Number(payAmount)
    if (!Number.isFinite(amount) || amount <= 0) {
      toast.error(t('Enter a valid amount'))
      return
    }
    run(() =>
      registerBillPayment(billId, {
        // 输入按展示币种录入，接口与账本仍收美元分。
        amount_cents: billingInputToCents(amount),
        method: payMethod,
        reference_no: payReference.trim() || undefined,
        remark: payRemark.trim() || undefined,
      })
    )
  }

  return (
    <Sheet open={!!billId} onOpenChange={onOpenChange}>
      <SheetContent side='right' className='flex w-full flex-col sm:max-w-2xl'>
        <SheetHeader>
          <SheetTitle className='flex items-center gap-2'>
            <span className='font-mono'>{statement?.statement_no || '-'}</span>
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
          {query.isLoading || !detail || !statement ? (
            <div className='text-muted-foreground flex h-40 items-center justify-center text-sm'>
              {t('Loading...')}
            </div>
          ) : (
            <>
              <BillDetailView
                detail={detail}
                actions={
                  <>
                    <div className='flex flex-wrap items-center gap-2'>
                      <Button
                        variant='outline'
                        size='sm'
                        onClick={() =>
                          downloadBillExport(
                            statement.id,
                            statement.statement_no
                          ).catch(handleServerError)
                        }
                      >
                        <Download className='size-4' />
                        {t('Export xlsx')}
                      </Button>
                      {statement.status === 'draft' ? (
                        <>
                          <Button
                            size='sm'
                            disabled={busy || !periodEnded}
                            onClick={() => run(() => issueBill(statement.id))}
                          >
                            {busy ? (
                              <Loader2 className='size-4 animate-spin' />
                            ) : (
                              <Send className='size-4' />
                            )}
                            {t('Issue statement')}
                          </Button>
                          <Button
                            variant='destructive'
                            size='sm'
                            onClick={() => onDelete(statement)}
                          >
                            <Trash2 className='size-4' />
                            {t('Delete draft')}
                          </Button>
                        </>
                      ) : null}
                    </div>
                    {statement.status === 'draft' && !periodEnded ? (
                      <p className='text-muted-foreground w-full text-xs'>
                        {t(
                          'Only statements for past billing periods can be issued'
                        )}
                      </p>
                    ) : null}
                  </>
                }
              />

              {isPayable(statement.status) ? (
                <section className='border-border/60 space-y-2 rounded-lg border p-3'>
                  <h3 className='text-sm font-semibold'>
                    {t('Register offline payment')}
                  </h3>
                  <div className='flex flex-wrap items-center gap-2 text-xs'>
                    <span className='text-muted-foreground'>
                      {t('Outstanding')}: {formatCents(unpaidCents)}
                    </span>
                    <button
                      type='button'
                      className='text-primary underline-offset-2 hover:underline'
                      onClick={() =>
                        setPayAmount(
                          centsToBillingInput(unpaidCents).toFixed(2)
                        )
                      }
                    >
                      {t('Fill outstanding')}
                    </button>
                  </div>
                  <div className='grid grid-cols-1 gap-2 sm:grid-cols-2'>
                    <Input
                      value={payAmount}
                      inputMode='decimal'
                      placeholder={t('Amount ({{currency}})', {
                        currency: billingCurrency,
                      })}
                      onChange={(event) => setPayAmount(event.target.value)}
                    />
                    <Select
                      items={paymentMethods.map((item) => ({
                        value: item.value,
                        label: t(item.label),
                      }))}
                      value={payMethod}
                      onValueChange={(value) => setPayMethod(String(value))}
                    >
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {paymentMethods.map((item) => (
                          <SelectItem key={item.value} value={item.value}>
                            {t(item.label)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    <Input
                      value={payReference}
                      placeholder={t('Bank reference number')}
                      onChange={(event) => setPayReference(event.target.value)}
                    />
                    <Input
                      value={payRemark}
                      placeholder={t('Remark')}
                      onChange={(event) => setPayRemark(event.target.value)}
                    />
                  </div>
                  <Button size='sm' disabled={busy} onClick={submitPayment}>
                    {busy ? <Loader2 className='size-4 animate-spin' /> : null}
                    {t('Register payment')}
                  </Button>
                </section>
              ) : null}

              {isRoot &&
              statement.status !== 'draft' &&
              statement.status !== 'void' &&
              statement.status !== 'paid' ? (
                <section className='space-y-2 rounded-lg border border-red-500/30 bg-red-500/5 p-3'>
                  <h3 className='text-sm font-semibold text-red-600'>
                    {t('Void statement')}
                  </h3>
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'Voiding restores the credit buckets and rolls back the receivable. It is rejected once any offline payment was received.'
                    )}
                  </p>
                  <div className='flex items-center gap-2'>
                    <Input
                      value={voidReason}
                      placeholder={t('Void reason (required)')}
                      onChange={(event) => setVoidReason(event.target.value)}
                    />
                    <Button
                      variant='destructive'
                      size='sm'
                      disabled={busy || !voidReason.trim()}
                      onClick={() =>
                        run(() => voidBill(statement.id, voidReason.trim()))
                      }
                    >
                      {t('Void')}
                    </Button>
                  </div>
                </section>
              ) : null}
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
