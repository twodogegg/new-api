/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
*/
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getRouteApi } from '@tanstack/react-router'
import { Info } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { useTableUrlState } from '@/hooks/use-table-url-state'

import {
  LogsFilterField,
  LogsFilterInput,
  LogsFilterToolbar,
} from '../logs-filter-toolbar'
import {
  getPromptHistoryConfig,
  getPromptSessions,
  updatePromptHistoryConfig,
  type PromptSessionQuery,
} from './api'
import { usePromptSessionColumns } from './columns'

const route = getRouteApi('/_authenticated/usage-logs/$section')

interface PromptDraft {
  search: string
  model: string
  username: string
}

type PromptSearchState = {
  promptSearch?: string
  promptModel?: string
  promptUsername?: string
}

function draftFromSearch(search: PromptSearchState): PromptDraft {
  return {
    search: search.promptSearch ?? '',
    model: search.promptModel ?? '',
    username: search.promptUsername ?? '',
  }
}

export function PromptHistory() {
  const { t } = useTranslation()
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<PromptDraft>(() => draftFromSearch(search))
  const applied = draftFromSearch(search)

  useEffect(() => {
    setDraft(draftFromSearch(search))
    // Reset drafts only when the URL-applied filters change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search.promptSearch, search.promptModel, search.promptUsername])

  const { pagination, onPaginationChange, ensurePageInRange } =
    useTableUrlState({
      search,
      navigate,
      pagination: { defaultPage: 1, defaultPageSize: 20 },
      globalFilter: { enabled: false },
    })

  const params: PromptSessionQuery = {
    p: pagination.pageIndex + 1,
    page_size: pagination.pageSize,
    search: applied.search || undefined,
    model_name: applied.model || undefined,
    username: applied.username || undefined,
  }
  const configQuery = useQuery({
    queryKey: ['prompt-history', 'config'],
    queryFn: getPromptHistoryConfig,
  })
  const sessionsQuery = useQuery({
    queryKey: ['prompt-history', 'sessions', params],
    queryFn: () => getPromptSessions(params),
    placeholderData: (previousData) => previousData,
  })
  const configMutation = useMutation({
    mutationFn: updatePromptHistoryConfig,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['prompt-history'] })
    },
  })

  const enabled = configQuery.data?.enabled ?? false
  const sessions = sessionsQuery.data?.items ?? []
  const columns = usePromptSessionColumns()
  const { table } = useDataTable({
    data: sessions,
    columns,
    getRowId: (session) => String(session.id),
    pagination,
    onPaginationChange,
    ensurePageInRange,
    totalCount: sessionsQuery.data?.total ?? 0,
    manualPagination: true,
    manualFiltering: true,
    enableSorting: false,
    enableRowSelection: false,
  })

  const hasFilters = Boolean(
    applied.search || applied.model || applied.username
  )
  const refetchSessions = sessionsQuery.refetch
  const commit = useCallback(
    (next: PromptDraft) => {
      const searchValue = next.search.trim()
      const modelValue = next.model.trim()
      const usernameValue = next.username.trim()
      if (
        searchValue === applied.search &&
        modelValue === applied.model &&
        usernameValue === applied.username
      ) {
        void refetchSessions()
        return
      }
      void navigate({
        to: '/usage-logs/$section',
        params: { section: 'prompt' },
        search: (previous) => ({
          ...previous,
          page: undefined,
          promptSearch: searchValue || undefined,
          promptModel: modelValue || undefined,
          promptUsername: usernameValue || undefined,
        }),
      })
    },
    [applied.model, applied.search, applied.username, navigate, refetchSessions]
  )
  const handleSearch = useCallback(() => commit(draft), [commit, draft])
  const handleReset = useCallback(() => {
    setDraft({ search: '', model: '', username: '' })
    commit({ search: '', model: '', username: '' })
  }, [commit])
  const handleKeyDown = useCallback(
    (event: React.KeyboardEvent) => {
      if (event.key === 'Enter') handleSearch()
    },
    [handleSearch]
  )

  const changeDraft = useCallback((patch: Partial<PromptDraft>) => {
    setDraft((current) => ({ ...current, ...patch }))
  }, [])

  const searchField = (
    <LogsFilterField>
      <LogsFilterInput
        aria-label={t('Search prompt sessions')}
        placeholder={t('Search prompt sessions')}
        value={draft.search}
        onChange={(event) => changeDraft({ search: event.target.value })}
        onKeyDown={handleKeyDown}
      />
    </LogsFilterField>
  )
  const advancedFilters = (
    <>
      <LogsFilterField>
        <LogsFilterInput
          aria-label={t('Model Name')}
          placeholder={t('Model Name')}
          value={draft.model}
          onChange={(event) => changeDraft({ model: event.target.value })}
          onKeyDown={handleKeyDown}
        />
      </LogsFilterField>
      <LogsFilterField>
        <LogsFilterInput
          aria-label={t('Username')}
          placeholder={t('Username')}
          value={draft.username}
          onChange={(event) => changeDraft({ username: event.target.value })}
          onKeyDown={handleKeyDown}
        />
      </LogsFilterField>
    </>
  )
  const advancedCount = [applied.model, applied.username].filter(Boolean).length
  const recordToggle = (
    <div className='flex items-center gap-1.5'>
      <span className='text-muted-foreground hidden text-xs whitespace-nowrap sm:inline'>
        {t('Record prompts')}
      </span>
      <Tooltip>
        <TooltipTrigger
          render={
            <Button
              variant='ghost'
              size='icon'
              className='text-muted-foreground hover:text-foreground size-7'
              aria-label={t(
                'Capture is off by default. Requests made while it is off are not stored.'
              )}
            />
          }
        >
          <Info aria-hidden='true' />
        </TooltipTrigger>
        <TooltipContent className='max-w-64'>
          {t(
            'Capture is off by default. Requests made while it is off are not stored.'
          )}
        </TooltipContent>
      </Tooltip>
      <Switch
        checked={enabled}
        disabled={configQuery.isPending || configMutation.isPending}
        onCheckedChange={(value) => configMutation.mutate(value)}
        aria-label={t('Record prompts')}
      />
    </div>
  )

  let emptyTitle = t('No prompt sessions')
  let emptyDescription = enabled
    ? t('Prompt requests will appear here after they are captured.')
    : t(
        'Enable prompt recording and send chat requests to populate this history.'
      )
  if (hasFilters) {
    emptyTitle = t('No prompt sessions match your search')
    emptyDescription = t('Try adjusting your search')
  }
  if (sessionsQuery.isError) {
    emptyTitle = t('Failed to load prompt sessions')
    emptyDescription = t('Try again later.')
  }

  return (
    <div className='flex h-full min-h-0 flex-col'>
      <DataTablePage
        table={table}
        columns={columns}
        isLoading={configQuery.isPending || sessionsQuery.isPending}
        isFetching={sessionsQuery.isFetching}
        emptyTitle={emptyTitle}
        emptyDescription={emptyDescription}
        emptyAction={
          sessionsQuery.isError ? (
            <Button
              size='sm'
              variant='outline'
              onClick={() => void sessionsQuery.refetch()}
            >
              {t('Retry')}
            </Button>
          ) : undefined
        }
        className='h-auto min-h-0 flex-1'
        applyHeaderSize
        getColumnClassName={() => 'py-2'}
        tableClassName='[&_[data-slot=table]]:text-[13px] [&_[data-slot=table]_td]:text-[13px] [&_[data-slot=table]_td_*]:text-[13px] [&_[data-slot=table]_th]:text-[13px] [&_[data-slot=table]_th_*]:text-[13px]'
        toolbar={
          <LogsFilterToolbar
            table={table}
            primaryFilters={searchField}
            advancedFilters={advancedFilters}
            actionStart={recordToggle}
            mobilePinnedFilters={searchField}
            mobileFilters={advancedFilters}
            mobileFilterCount={advancedCount}
            advancedFilterCount={advancedCount}
            hasAdvancedActiveFilters={advancedCount > 0}
            hasActiveFilters={hasFilters}
            searchLoading={sessionsQuery.isFetching}
            onSearch={handleSearch}
            onReset={handleReset}
          />
        }
      />
    </div>
  )
}
