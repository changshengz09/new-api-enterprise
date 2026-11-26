import { useQuery } from '@tanstack/react-query'
import { ChevronsUpDown, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { useDebounce } from '@/hooks'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { getEnterpriseOwnerCandidates } from '../api'
import { enterpriseOwnerLabel } from '../lib'
import type { EnterpriseOwnerCandidate } from '../types'

interface Props {
  value: EnterpriseOwnerCandidate | null
  onValueChange: (candidate: EnterpriseOwnerCandidate | null) => void
  disabled?: boolean
  invalid?: boolean
}

export function EnterpriseOwnerSelect({
  value,
  onValueChange,
  disabled,
  invalid,
}: Props) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const keyword = useDebounce(search.trim(), 300)

  const candidatesQuery = useQuery({
    queryKey: ['enterprise-owner-candidates', keyword],
    queryFn: async () => {
      const result = requireServerSuccess(
        await getEnterpriseOwnerCandidates({ keyword, limit: 20 })
      )
      return result.data?.items ?? []
    },
    enabled: open,
    staleTime: 30_000,
    placeholderData: (prev) => prev,
  })

  const candidates = candidatesQuery.data ?? []

  return (
    <Popover
      open={open}
      onOpenChange={(nextOpen) => {
        setOpen(nextOpen)
        if (!nextOpen) setSearch('')
      }}
    >
      <PopoverTrigger
        render={
          <Button
            type='button'
            variant='outline'
            role='combobox'
            aria-expanded={open}
            aria-invalid={invalid || undefined}
            disabled={disabled}
            className={cn(
              'h-auto min-h-8 w-full justify-between gap-2 px-2.5 py-2 text-start font-normal shadow-none',
              invalid && 'border-destructive'
            )}
          />
        }
      >
        <span className='min-w-0 flex-1'>
          {value ? (
            <>
              <span className='block truncate font-medium'>
                {enterpriseOwnerLabel(value)}
              </span>
              <span className='text-muted-foreground block truncate text-xs'>
                {value.email ? `${value.email} · ` : ''}#{value.id}
              </span>
            </>
          ) : (
            <span className='text-muted-foreground'>
              {t('Select owner user')}
            </span>
          )}
        </span>
        <ChevronsUpDown
          aria-hidden='true'
          className='size-4 shrink-0 opacity-50'
        />
      </PopoverTrigger>
      <PopoverContent
        className='data-closed:zoom-out-100 data-open:zoom-in-100 w-[var(--anchor-width)] overflow-hidden rounded-xl p-0 shadow-lg'
        onWheel={(event) => event.stopPropagation()}
        onTouchMove={(event) => event.stopPropagation()}
        onPointerDown={(event) => event.stopPropagation()}
      >
        <Command shouldFilter={false}>
          <CommandInput
            placeholder={t('Search by username, display name, email or ID')}
            value={search}
            onValueChange={setSearch}
          />
          <CommandList className='max-h-[320px]'>
            {candidatesQuery.isFetching ? (
              <div className='text-muted-foreground flex items-center justify-center gap-2 py-4 text-sm'>
                <Loader2 className='size-4 animate-spin' />
                {t('Loading...')}
              </div>
            ) : null}
            {candidatesQuery.isError ? (
              <div className='text-destructive py-4 text-center text-sm'>
                {t('Failed to load users')}
              </div>
            ) : null}
            {!candidatesQuery.isFetching && !candidatesQuery.isError ? (
              <CommandEmpty>{t('No matching users')}</CommandEmpty>
            ) : null}
            <CommandGroup>
              {candidates.map((candidate) => {
                const boundEnterpriseId = candidate.enterprise_id || 0
                const bound = boundEnterpriseId > 0
                return (
                  <CommandItem
                    key={candidate.id}
                    value={String(candidate.id)}
                    disabled={bound}
                    data-checked={value?.id === candidate.id}
                    onSelect={() => {
                      onValueChange(candidate)
                      setOpen(false)
                      setSearch('')
                    }}
                    className='items-start gap-2'
                  >
                    <span className='min-w-0 flex-1'>
                      <span className='block truncate font-medium'>
                        {enterpriseOwnerLabel(candidate)}
                      </span>
                      <span className='text-muted-foreground block truncate text-xs'>
                        {candidate.email ? `${candidate.email} · ` : ''}#
                        {candidate.id}
                      </span>
                      {bound ? (
                        <span className='block truncate text-xs text-amber-600 dark:text-amber-500'>
                          {t('Already bound to enterprise {{name}}', {
                            name: candidate.enterprise_name,
                          })}
                        </span>
                      ) : null}
                    </span>
                  </CommandItem>
                )
              })}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
