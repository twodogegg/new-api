/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PublicLayout } from '@/components/layout'
import { PageTransition } from '@/components/page-transition'
import { useGsapReveal } from '@/hooks/use-gsap-reveal'

import {
  LoadingSkeleton,
  EmptyState,
  SearchBar,
  PricingTable,
  PricingSidebar,
  PricingToolbar,
  ModelCardGrid,
  ModelDetailsDrawer,
} from './components'
import { EXCLUDED_GROUPS, VIEW_MODES } from './constants'
import { useFilters } from './hooks/use-filters'
import { usePricingData } from './hooks/use-pricing-data'

export function Pricing() {
  const { t } = useTranslation()
  const pageRef = useGsapReveal<HTMLDivElement>()
  const [selectedModelName, setSelectedModelName] = useState<string | null>(
    null
  )

  const {
    models,
    vendors,
    groupRatio,
    usableGroup,
    endpointMap,
    autoGroups,
    modelOrder,
    isLoading,
    priceRate,
    usdExchangeRate,
  } = usePricingData()

  const {
    searchInput,
    sortBy,
    vendorFilter,
    groupFilter,
    quotaTypeFilter,
    endpointTypeFilter,
    tagFilter,
    tokenUnit,
    viewMode,
    showRechargePrice,
    setSearchInput,
    setSortBy,
    setVendorFilter,
    setGroupFilter,
    setQuotaTypeFilter,
    setEndpointTypeFilter,
    setTagFilter,
    setTokenUnit,
    setViewMode,
    setShowRechargePrice,
    filteredModels,
    hasActiveFilters,
    activeFilterCount,
    availableTags,
    clearFilters,
    clearSearch,
  } = useFilters(models || [], modelOrder)

  const handleModelClick = useCallback((modelName: string) => {
    setSelectedModelName(modelName)
  }, [])

  const selectedModel = useMemo(
    () =>
      selectedModelName
        ? (models || []).find(
            (model) => model.model_name === selectedModelName
          ) || null
        : null,
    [models, selectedModelName]
  )

  const availableGroups = useMemo(
    () =>
      Object.keys(usableGroup || {}).filter(
        (g) => !EXCLUDED_GROUPS.includes(g)
      ),
    [usableGroup]
  )

  const mediaModelCount = useMemo(
    () =>
      (models || []).filter(
        (model) =>
          model.image_billing_mode === 'per_size' ||
          model.video_billing_mode === 'per_second'
      ).length,
    [models]
  )

  const billingModeCount = useMemo(
    () =>
      new Set(
        (models || []).map((model) => {
          if (model.image_billing_mode === 'per_size') return 'image'
          if (model.video_billing_mode === 'per_second') return 'video'
          if (model.billing_mode === 'tiered_expr') return 'dynamic'
          return model.quota_type === 0 ? 'token' : 'request'
        })
      ).size,
    [models]
  )

  const handleClearAll = useCallback(() => {
    clearFilters()
    clearSearch()
  }, [clearFilters, clearSearch])

  const renderPricingContent = () => {
    if (filteredModels.length === 0) {
      return (
        <EmptyState
          searchQuery={searchInput}
          hasActiveFilters={hasActiveFilters}
          onClearFilters={handleClearAll}
        />
      )
    }

    if (viewMode === VIEW_MODES.CARD) {
      return (
        <ModelCardGrid
          models={filteredModels}
          onModelClick={handleModelClick}
          priceRate={priceRate}
          usdExchangeRate={usdExchangeRate}
          tokenUnit={tokenUnit}
          showRechargePrice={showRechargePrice}
          selectedGroup={groupFilter}
        />
      )
    }

    return (
      <PricingTable
        models={filteredModels}
        priceRate={priceRate}
        usdExchangeRate={usdExchangeRate}
        tokenUnit={tokenUnit}
        showRechargePrice={showRechargePrice}
        selectedGroup={groupFilter}
        onModelClick={handleModelClick}
      />
    )
  }

  if (isLoading) {
    return (
      <PublicLayout showMainContainer={false}>
        <div className='mx-auto w-full max-w-[1800px] px-3 pt-16 pb-8 sm:px-6 sm:pt-20 sm:pb-10 xl:px-8'>
          <LoadingSkeleton viewMode={viewMode} />
        </div>
      </PublicLayout>
    )
  }

  return (
    <PublicLayout showMainContainer={false}>
      <div
        ref={pageRef}
        className='bg-background text-foreground relative min-h-dvh [--background:#050507] [--border:#27272a] [--card:#0b0b0d] [--foreground:#f5f5f4] [--muted-foreground:#8c8c92] [--muted:#18181b] [--primary-foreground:#050507] [--primary:#d8ff3e]'
      >
        <div
          aria-hidden
          className='pointer-events-none absolute inset-x-0 top-0 h-[520px] opacity-25 dark:opacity-[0.09]'
          style={{
            background: [
              'radial-gradient(ellipse 55% 50% at 12% 12%, rgba(216,255,62,0.12) 0%, transparent 72%)',
              'radial-gradient(ellipse 45% 42% at 86% 8%, rgba(255,255,255,0.05) 0%, transparent 72%)',
            ].join(', '),
            maskImage:
              'linear-gradient(to bottom, black 40%, transparent 100%)',
            WebkitMaskImage:
              'linear-gradient(to bottom, black 40%, transparent 100%)',
          }}
        />
        <PageTransition className='relative mx-auto w-full max-w-[1800px] px-3 pt-16 pb-8 sm:px-6 sm:pt-20 sm:pb-10 xl:px-8'>
          <header className='relative -mx-3 mb-10 overflow-hidden bg-[#050507] px-5 pt-10 pb-8 text-white sm:-mx-6 sm:px-8 sm:pt-14 sm:pb-10 xl:-mx-8 xl:px-12'>
            <div
              aria-hidden
              className='pointer-events-none absolute inset-0 opacity-80'
              style={{
                background:
                  'radial-gradient(circle at 75% 20%, rgba(216,255,62,0.13), transparent 34%), linear-gradient(120deg, transparent 0 58%, rgba(255,255,255,0.06) 58% 58.2%, transparent 58.2% 100%)',
              }}
            />
            <div className='relative grid gap-10 lg:grid-cols-[minmax(0,1fr)_420px] lg:items-end'>
              <div data-gsap-reveal>
                <p className='mb-5 text-[11px] font-semibold tracking-[0.18em] text-[#d8ff3e] uppercase'>
                  {t('Model intelligence')}
                </p>
                <h1 className='max-w-3xl text-[clamp(3.25rem,8vw,7rem)] leading-[0.9] font-bold tracking-[-0.07em]'>
                  {t('Model intelligence, not a price list')}
                </h1>
                <p className='mt-6 max-w-xl text-sm leading-relaxed text-white/60 sm:text-base'>
                  {t('Compare text, image, and video economics in one view.')}
                </p>
                <div className='mt-9 grid max-w-xl grid-cols-3 gap-3 text-sm'>
                  <div data-gsap-reveal>
                    <span className='font-mono text-2xl font-semibold tracking-[-0.05em] text-white tabular-nums'>
                      {models?.length || 0}
                    </span>{' '}
                    <span className='mt-1 block text-xs text-white/45'>
                      {t('Models')}
                    </span>
                  </div>
                  <div data-gsap-reveal>
                    <span className='font-mono text-2xl font-semibold tracking-[-0.05em] text-white tabular-nums'>
                      {vendors?.length || 0}
                    </span>{' '}
                    <span className='mt-1 block text-xs text-white/45'>
                      {t('Vendor')}
                    </span>
                  </div>
                  <div data-gsap-reveal>
                    <span className='font-mono text-2xl font-semibold tracking-[-0.05em] text-[#d8ff3e] tabular-nums'>
                      {mediaModelCount}
                    </span>{' '}
                    <span className='mt-1 block text-xs text-white/45'>
                      {t('Media pricing')}
                    </span>
                  </div>
                </div>
              </div>
              <div data-gsap-reveal className='lg:pb-1'>
                <SearchBar
                  value={searchInput}
                  onChange={setSearchInput}
                  onClear={clearSearch}
                  placeholder={t(
                    'Search model name, provider, endpoint, or tag...'
                  )}
                  className='w-full'
                />
                <div className='mt-3 flex items-center justify-between text-xs text-white/45'>
                  <span>{t('Billing Mode')}</span>
                  <span className='font-mono text-[#d8ff3e] tabular-nums'>
                    {billingModeCount}
                  </span>
                </div>
              </div>
            </div>
          </header>

          <div
            data-gsap-reveal
            className='grid gap-5 xl:grid-cols-[290px_minmax(0,1fr)]'
          >
            <PricingSidebar
              quotaTypeFilter={quotaTypeFilter}
              endpointTypeFilter={endpointTypeFilter}
              vendorFilter={vendorFilter}
              groupFilter={groupFilter}
              tagFilter={tagFilter}
              onQuotaTypeChange={setQuotaTypeFilter}
              onEndpointTypeChange={setEndpointTypeFilter}
              onVendorChange={setVendorFilter}
              onGroupChange={setGroupFilter}
              onTagChange={setTagFilter}
              vendors={vendors || []}
              groups={availableGroups}
              groupRatios={groupRatio}
              tags={availableTags}
              models={models || []}
              hasActiveFilters={hasActiveFilters}
              onClearFilters={clearFilters}
              className='hover-scrollbar sticky top-20 hidden max-h-[calc(100dvh-6rem)] self-start overflow-y-auto xl:block'
            />

            <main className='min-w-0 space-y-5'>
              <PricingToolbar
                filteredCount={filteredModels.length}
                totalCount={models?.length}
                sortBy={sortBy}
                onSortChange={setSortBy}
                tokenUnit={tokenUnit}
                onTokenUnitChange={setTokenUnit}
                showRechargePrice={showRechargePrice}
                onRechargePriceChange={setShowRechargePrice}
                viewMode={viewMode}
                onViewModeChange={setViewMode}
                quotaTypeFilter={quotaTypeFilter}
                endpointTypeFilter={endpointTypeFilter}
                vendorFilter={vendorFilter}
                groupFilter={groupFilter}
                tagFilter={tagFilter}
                onQuotaTypeChange={setQuotaTypeFilter}
                onEndpointTypeChange={setEndpointTypeFilter}
                onVendorChange={setVendorFilter}
                onGroupChange={setGroupFilter}
                onTagChange={setTagFilter}
                vendors={vendors || []}
                groups={availableGroups}
                groupRatios={groupRatio}
                tags={availableTags}
                models={models || []}
                hasActiveFilters={hasActiveFilters}
                activeFilterCount={activeFilterCount}
                onClearFilters={clearFilters}
              />

              {renderPricingContent()}
            </main>
          </div>

          {selectedModel && (
            <ModelDetailsDrawer
              open={Boolean(selectedModel)}
              onOpenChange={(open) => {
                if (!open) setSelectedModelName(null)
              }}
              model={selectedModel}
              groupRatio={groupRatio || {}}
              usableGroup={usableGroup || {}}
              endpointMap={
                (endpointMap as Record<
                  string,
                  { path?: string; method?: string }
                >) || {}
              }
              autoGroups={autoGroups || []}
              priceRate={priceRate ?? 1}
              usdExchangeRate={usdExchangeRate ?? 1}
              tokenUnit={tokenUnit}
              showRechargePrice={showRechargePrice}
            />
          )}
        </PageTransition>
      </div>
    </PublicLayout>
  )
}
