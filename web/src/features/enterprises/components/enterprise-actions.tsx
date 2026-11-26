import { Loader2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { parseQuotaFromDollars, quotaUnitsToEditableAmount } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import {
  updateEnterpriseCredit,
  updateEnterpriseMode,
  updateEnterpriseStatus,
} from '../api'
import {
  ENTERPRISE_STATUS_ENABLED,
  ENTERPRISE_STATUS_SUSPENDED,
  billingModeLabel,
} from '../lib'
import type { Enterprise } from '../types'

interface ActionProps {
  enterprise: Enterprise | null
  onOpenChange: (open: boolean) => void
  onDone: () => void
}

export function EnterpriseCreditDialog({
  enterprise,
  onOpenChange,
  onDone,
}: ActionProps) {
  const { t } = useTranslation()
  const [value, setValue] = useState('0')
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (enterprise) {
      setValue(String(quotaUnitsToEditableAmount(enterprise.credit_limit || 0)))
    }
  }, [enterprise])

  const submit = async () => {
    if (!enterprise) return
    setSaving(true)
    try {
      const res = await updateEnterpriseCredit(
        enterprise.id,
        parseQuotaFromDollars(Number(value) || 0)
      )
      if (res.success) {
        toast.success(t('Credit limit updated'))
        onOpenChange(false)
        onDone()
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
    <Dialog open={!!enterprise} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{t('Adjust credit limit')}</DialogTitle>
          <DialogDescription>
            {t(
              'The credit limit is a soft threshold: usage above it only triggers alerts, never rejects requests.'
            )}
          </DialogDescription>
        </DialogHeader>
        <label className='space-y-1.5'>
          <span className='text-sm font-medium'>{t('Credit limit')}</span>
          <Input
            value={value}
            inputMode='decimal'
            onChange={(event) => setValue(event.target.value)}
          />
        </label>
        <DialogFooter>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={submit} disabled={saving}>
            {saving ? <Loader2 className='size-4 animate-spin' /> : null}
            {t('Save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function EnterpriseModeDialog({
  enterprise,
  onOpenChange,
  onDone,
}: ActionProps) {
  const { t } = useTranslation()
  const [saving, setSaving] = useState(false)
  const target =
    enterprise?.billing_mode === 'postpaid' ? 'prepaid' : 'postpaid'

  const submit = async () => {
    if (!enterprise) return
    setSaving(true)
    try {
      const res = await updateEnterpriseMode(enterprise.id, target)
      if (res.success) {
        toast.success(t('Billing mode updated'))
        onOpenChange(false)
        onDone()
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
    <Dialog open={!!enterprise} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>{t('Switch billing mode')}</DialogTitle>
          <DialogDescription>
            {t(
              'Switching requires zero credit occupancy and zero unpaid bills. Switching to postpaid forces every token of the owner to unlimited quota.'
            )}
          </DialogDescription>
        </DialogHeader>
        <div className='border-border/60 bg-muted/40 rounded-lg border p-3 text-sm'>
          <div className='flex items-center justify-between'>
            <span className='text-muted-foreground'>{t('Current')}</span>
            <span className='font-medium'>
              {billingModeLabel(enterprise?.billing_mode || 'prepaid')}
            </span>
          </div>
          <div className='mt-2 flex items-center justify-between'>
            <span className='text-muted-foreground'>{t('After switch')}</span>
            <span className='font-medium text-indigo-600'>
              {billingModeLabel(target)}
            </span>
          </div>
        </div>
        <DialogFooter>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={submit} disabled={saving}>
            {saving ? <Loader2 className='size-4 animate-spin' /> : null}
            {t('Confirm switch')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function EnterpriseStatusDialog({
  enterprise,
  onOpenChange,
  onDone,
}: ActionProps) {
  const { t } = useTranslation()
  const [saving, setSaving] = useState(false)
  const suspending = enterprise?.status === ENTERPRISE_STATUS_ENABLED
  const target = suspending
    ? ENTERPRISE_STATUS_SUSPENDED
    : ENTERPRISE_STATUS_ENABLED

  const submit = async () => {
    if (!enterprise) return
    setSaving(true)
    try {
      const res = await updateEnterpriseStatus(enterprise.id, target)
      if (res.success) {
        toast.success(
          suspending ? t('Enterprise suspended') : t('Enterprise resumed')
        )
        onOpenChange(false)
        onDone()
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
    <Dialog open={!!enterprise} onOpenChange={onOpenChange}>
      <DialogContent className='sm:max-w-md'>
        <DialogHeader>
          <DialogTitle>
            {suspending ? t('Suspend enterprise') : t('Resume enterprise')}
          </DialogTitle>
          <DialogDescription>
            {suspending
              ? t(
                  'Suspending takes effect immediately on every node: new requests are rejected while in-flight requests settle normally.'
                )
              : t('Resuming accepts new requests again.')}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant='outline' onClick={() => onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button
            variant={suspending ? 'destructive' : 'default'}
            onClick={submit}
            disabled={saving}
          >
            {saving ? <Loader2 className='size-4 animate-spin' /> : null}
            {suspending ? t('Suspend') : t('Resume')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
