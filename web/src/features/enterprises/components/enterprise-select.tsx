import { useQuery } from '@tanstack/react-query'
import { ChevronsUpDown, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Command,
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

import { getEnterpriseOptions } from '../api'
import type { EnterpriseOption } from '../types'

interface Props {
  value: EnterpriseOption | null
  onValueChange: (option: EnterpriseOption | null) => void
  placeholder?: string
  /** 为 true 时在候选项顶部提供「全部企业」，选中即回调 null。 */
  allowClear?: boolean
  disabled?: boolean
  invalid?: boolean
  className?: string
}

export function EnterpriseSelect(props: Props) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const keyword = useDebounce(search.trim(), 300)

  const optionsQuery = useQuery({
    queryKey: ['enterprise-options', keyword],
    queryFn: async () => {
      const result = requireServerSuccess(
        await getEnterpriseOptions({ keyword, limit: 20 })
      )
      return result.data?.items ?? []
    },
    enabled: open,
    staleTime: 30_000,
    placeholderData: (prev) => prev,
  })

  const options = optionsQuery.data ?? []
  const selected = props.value

  const close = () => {
    setOpen(false)
    setSearch('')
  }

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
            aria-invalid={props.invalid || undefined}
            disabled={props.disabled}
            className={cn(
              'h-auto min-h-8 w-full justify-between gap-2 px-2.5 py-2 text-start font-normal shadow-none',
              props.invalid && 'border-destructive',
              props.className
            )}
          />
        }
      >
        <span className='min-w-0 flex-1'>
          {selected ? (
            <>
              <span className='block truncate font-medium'>
                {selected.name || `#${selected.id}`}
              </span>
              <span className='text-muted-foreground block truncate text-xs'>
                {selected.code ? `${selected.code} · ` : ''}#{selected.id}
              </span>
            </>
          ) : (
            <span className='text-muted-foreground'>
              {props.placeholder ?? t('Select enterprise')}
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
            placeholder={t('Search enterprises by name, code or ID')}
            value={search}
            onValueChange={setSearch}
          />
          <CommandList className='max-h-[320px]'>
            {props.allowClear ? (
              <CommandGroup>
                <CommandItem
                  value='__all__'
                  data-checked={!selected}
                  onSelect={() => {
                    props.onValueChange(null)
                    close()
                  }}
                >
                  {t('All enterprises')}
                </CommandItem>
              </CommandGroup>
            ) : null}
            {optionsQuery.isFetching ? (
              <div className='text-muted-foreground flex items-center justify-center gap-2 py-4 text-sm'>
                <Loader2 className='size-4 animate-spin' />
                {t('Loading...')}
              </div>
            ) : null}
            {optionsQuery.isError ? (
              <div className='text-destructive py-4 text-center text-sm'>
                {t('Failed to load enterprises')}
              </div>
            ) : null}
            {!optionsQuery.isFetching &&
            !optionsQuery.isError &&
            options.length === 0 ? (
              <div className='text-muted-foreground py-4 text-center text-sm'>
                {t('No matching enterprises')}
              </div>
            ) : null}
            <CommandGroup>
              {options.map((option) => (
                <CommandItem
                  key={option.id}
                  value={String(option.id)}
                  data-checked={selected?.id === option.id}
                  onSelect={() => {
                    props.onValueChange(option)
                    close()
                  }}
                  className='items-start gap-2'
                >
                  <span className='min-w-0 flex-1'>
                    <span className='block truncate font-medium'>
                      {option.name || `#${option.id}`}
                    </span>
                    <span className='text-muted-foreground block truncate text-xs'>
                      {option.code ? `${option.code} · ` : ''}#{option.id}
                    </span>
                  </span>
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
