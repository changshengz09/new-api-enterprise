import { Loader2 } from 'lucide-react'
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
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { parseQuotaFromDollars, quotaUnitsToEditableAmount } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { cn } from '@/lib/utils'

import { createEnterprise, updateEnterprise } from '../api'
import { enterpriseOwnerLabel } from '../lib'
import type {
  Enterprise,
  EnterpriseOwner,
  EnterpriseOwnerCandidate,
} from '../types'
import { EnterpriseOwnerSelect } from './enterprise-owner-select'

interface Props {
  open: boolean
  onOpenChange: (open: boolean) => void
  enterprise?: Enterprise | null
  owner?: EnterpriseOwner | null
  onSaved: () => void
}

interface FormState {
  name: string
  code: string
  discountPercent: string
  settlementDay: string
  paymentTermsMonths: string
  timeZone: string
  invoiceTitle: string
  taxNo: string
  maxRequestQuota: string
  hardStopQuota: string
  creditLimit: string
}

/** 账期只允许整自然月：月结、双月结、季结、半年结。 */
const PAYMENT_TERMS_MONTH_OPTIONS = [1, 2, 3, 6]

const emptyForm: FormState = {
  name: '',
  code: '',
  discountPercent: '100',
  settlementDay: '1',
  paymentTermsMonths: '1',
  timeZone: 'Asia/Shanghai',
  invoiceTitle: '',
  taxNo: '',
  maxRequestQuota: '0',
  hardStopQuota: '0',
  creditLimit: '0',
}

function toForm(enterprise: Enterprise): FormState {
  return {
    name: enterprise.name,
    code: enterprise.code,
    discountPercent: String(enterprise.discount_permille / 10),
    settlementDay: String(enterprise.settlement_day),
    paymentTermsMonths: String(enterprise.payment_terms_months || 1),
    timeZone: enterprise.time_zone,
    invoiceTitle: enterprise.invoice_title,
    taxNo: enterprise.tax_no,
    maxRequestQuota: String(
      quotaUnitsToEditableAmount(enterprise.max_request_quota || 0)
    ),
    hardStopQuota: String(
      quotaUnitsToEditableAmount(enterprise.hard_stop_quota || 0)
    ),
    creditLimit: String(
      quotaUnitsToEditableAmount(enterprise.credit_limit || 0)
    ),
  }
}

export function EnterpriseFormSheet({
  open,
  onOpenChange,
  enterprise,
  owner,
  onSaved,
}: Props) {
  const { t } = useTranslation()
  const [form, setForm] = useState<FormState>(emptyForm)
  const [selectedOwner, setSelectedOwner] =
    useState<EnterpriseOwnerCandidate | null>(null)
  const [saving, setSaving] = useState(false)
  const isEdit = !!enterprise

  useEffect(() => {
    if (!open) return
    setForm(enterprise ? toForm(enterprise) : emptyForm)
    setSelectedOwner(null)
  }, [open, enterprise])

  const set = (key: keyof FormState, value: string) =>
    setForm((prev) => ({ ...prev, [key]: value }))

  const submit = async () => {
    if (!form.name.trim() || !form.code.trim()) {
      toast.error(t('Enterprise name and code are required'))
      return
    }
    if (!isEdit && !selectedOwner) {
      toast.error(t('Select the owner user of the enterprise'))
      return
    }
    const payload = {
      user_id: selectedOwner?.id,
      name: form.name.trim(),
      code: form.code.trim(),
      discount_permille: Math.round(Number(form.discountPercent || 100) * 10),
      settlement_day: Number(form.settlementDay) || 1,
      payment_terms_months: Number(form.paymentTermsMonths) || 1,
      time_zone: form.timeZone.trim(),
      invoice_title: form.invoiceTitle.trim(),
      tax_no: form.taxNo.trim(),
      max_request_quota: parseQuotaFromDollars(
        Number(form.maxRequestQuota) || 0
      ),
      hard_stop_quota: parseQuotaFromDollars(Number(form.hardStopQuota) || 0),
      credit_limit: parseQuotaFromDollars(Number(form.creditLimit) || 0),
    }
    setSaving(true)
    try {
      const res = isEdit
        ? await updateEnterprise(enterprise.id, payload)
        : await createEnterprise(payload)
      if (res.success) {
        toast.success(isEdit ? t('Update succeeded') : t('Create succeeded'))
        onOpenChange(false)
        onSaved()
      } else {
        handleServerError(res)
      }
    } catch (error) {
      handleServerError(error)
    } finally {
      setSaving(false)
    }
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent side='right' className='flex w-full flex-col sm:max-w-lg'>
        <SheetHeader>
          <SheetTitle>
            {isEdit ? t('Edit enterprise') : t('Create enterprise')}
          </SheetTitle>
          <SheetDescription>
            {t(
              'Bind one main account, define the billing period and the credit policy. Wallet top-ups are blocked for postpaid accounts.'
            )}
          </SheetDescription>
        </SheetHeader>

        <div className='flex-1 space-y-6 overflow-y-auto px-4 pb-4'>
          <section className='space-y-3'>
            <h3 className='text-muted-foreground text-xs font-semibold tracking-wide uppercase'>
              {t('Basic information')}
            </h3>
            <div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
              {isEdit ? (
                <Field
                  label={t('Owner user')}
                  hint={t('The owner account cannot be changed after creation')}
                  className='sm:col-span-2'
                >
                  <div className='border-input bg-muted/40 rounded-lg border px-2.5 py-2 text-sm'>
                    <div className='truncate font-medium'>
                      {owner ? enterpriseOwnerLabel(owner) : t('Unknown user')}
                    </div>
                    <div className='text-muted-foreground truncate font-mono text-xs'>
                      #{enterprise?.user_id}
                      {owner?.email ? ` · ${owner.email}` : ''}
                    </div>
                  </div>
                </Field>
              ) : (
                <Field
                  label={t('Owner user')}
                  hint={t(
                    'Bind an existing user as the enterprise main account'
                  )}
                  className='sm:col-span-2'
                >
                  <EnterpriseOwnerSelect
                    value={selectedOwner}
                    onValueChange={setSelectedOwner}
                  />
                </Field>
              )}
              <Field label={t('Enterprise name')}>
                <Input
                  value={form.name}
                  placeholder={t('Acme Cloud')}
                  onChange={(event) => set('name', event.target.value)}
                />
              </Field>
              <Field label={t('Enterprise code')}>
                <Input
                  value={form.code}
                  placeholder='ACME'
                  onChange={(event) =>
                    set('code', event.target.value.toUpperCase())
                  }
                />
              </Field>
              <Field label={t('Invoice title')}>
                <Input
                  value={form.invoiceTitle}
                  onChange={(event) => set('invoiceTitle', event.target.value)}
                />
              </Field>
              <Field label={t('Tax number')}>
                <Input
                  value={form.taxNo}
                  onChange={(event) => set('taxNo', event.target.value)}
                />
              </Field>
            </div>
          </section>

          <section className='space-y-3'>
            <h3 className='text-muted-foreground text-xs font-semibold tracking-wide uppercase'>
              {t('Billing configuration')}
            </h3>
            <div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
              <Field
                label={t('Discount percent')}
                hint={t('100 means no discount')}
              >
                <Input
                  value={form.discountPercent}
                  inputMode='decimal'
                  onChange={(event) =>
                    set('discountPercent', event.target.value)
                  }
                />
              </Field>
              <Field label={t('Settlement day')} hint={t('Between 1 and 28')}>
                <Input
                  value={form.settlementDay}
                  inputMode='numeric'
                  onChange={(event) => set('settlementDay', event.target.value)}
                />
              </Field>
              <Field
                label={t('Payment term (months)')}
                hint={t(
                  'Due date = issue date + N calendar months, same day; when the issue date is the month end, the target month end is used.'
                )}
              >
                <Select
                  items={PAYMENT_TERMS_MONTH_OPTIONS.map((months) => ({
                    value: String(months),
                    label: t('{{months}} month(s)', { months }),
                  }))}
                  value={form.paymentTermsMonths}
                  onValueChange={(value) =>
                    set('paymentTermsMonths', String(value))
                  }
                >
                  <SelectTrigger className='w-full'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {PAYMENT_TERMS_MONTH_OPTIONS.map((months) => (
                      <SelectItem key={months} value={String(months)}>
                        {t('{{months}} month(s)', { months })}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </Field>
              <Field
                label={t('Time zone')}
                hint={t('IANA name, empty means server time zone')}
              >
                <Input
                  value={form.timeZone}
                  placeholder='Asia/Shanghai'
                  onChange={(event) => set('timeZone', event.target.value)}
                />
              </Field>
              {!isEdit ? (
                <Field
                  label={t('Credit limit')}
                  hint={t('Soft threshold, over-limit only alerts')}
                >
                  <Input
                    value={form.creditLimit}
                    inputMode='decimal'
                    onChange={(event) => set('creditLimit', event.target.value)}
                  />
                </Field>
              ) : null}
              <Field
                label={t('Max request quota')}
                hint={t('0 means unlimited')}
              >
                <Input
                  value={form.maxRequestQuota}
                  inputMode='decimal'
                  onChange={(event) =>
                    set('maxRequestQuota', event.target.value)
                  }
                />
              </Field>
              <Field
                label={t('Hard stop quota')}
                hint={t('0 disables the emergency stop')}
              >
                <Input
                  value={form.hardStopQuota}
                  inputMode='decimal'
                  onChange={(event) => set('hardStopQuota', event.target.value)}
                />
              </Field>
            </div>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Amounts follow the site display currency. Credit limit changes are audited and require the root role.'
              )}
            </p>
          </section>
        </div>

        <SheetFooter className='flex-row justify-end gap-2 border-t px-4 py-3'>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={submit} disabled={saving}>
            {saving ? <Loader2 className='size-4 animate-spin' /> : null}
            {isEdit ? t('Save changes') : t('Create enterprise')}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}

function Field({
  label,
  hint,
  className,
  children,
}: {
  label: string
  hint?: string
  className?: string
  children: React.ReactNode
}) {
  return (
    <label className={cn('space-y-1.5', className)}>
      <span className='text-sm font-medium'>{label}</span>
      {children}
      {hint ? (
        <span className='text-muted-foreground block text-xs'>{hint}</span>
      ) : null}
    </label>
  )
}
