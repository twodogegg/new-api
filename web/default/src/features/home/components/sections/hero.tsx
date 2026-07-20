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
import { Link } from '@tanstack/react-router'
import { ArrowRight, BookOpen } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useGsapReveal } from '@/hooks/use-gsap-reveal'
import { useStatus } from '@/hooks/use-status'

interface HeroProps {
  className?: string
  isAuthenticated?: boolean
}

export function Hero(props: HeroProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const heroRef = useGsapReveal<HTMLElement>()
  const docsUrl =
    (status?.docs_link as string | undefined) || 'https://docs.newapi.pro'

  const renderDocsButton = () => {
    const isExternal = docsUrl.startsWith('http')
    if (isExternal) {
      return (
        <Button
          variant='outline'
          className='group inline-flex h-12 items-center gap-1.5 rounded-none border-white/25 bg-transparent px-6 text-sm font-medium text-white hover:border-white hover:bg-white hover:text-black'
          render={
            <a href={docsUrl} target='_blank' rel='noopener noreferrer' />
          }
        >
          <BookOpen className='text-muted-foreground/80 group-hover:text-foreground size-4 transition-colors duration-200' />
          <span>{t('Docs')}</span>
        </Button>
      )
    }
    return (
      <Button
        variant='outline'
        className='group inline-flex h-12 items-center gap-1.5 rounded-none border-white/25 bg-transparent px-6 text-sm font-medium text-white hover:border-white hover:bg-white hover:text-black'
        render={<Link to={docsUrl} />}
      >
        <BookOpen className='text-muted-foreground/80 group-hover:text-foreground size-4 transition-colors duration-200' />
        <span>{t('Docs')}</span>
      </Button>
    )
  }

  return (
    <section
      ref={heroRef}
      className='relative z-10 mt-16 min-h-[calc(100dvh-4rem)] overflow-hidden bg-[#050507] text-white'
    >
      <div className='grid min-h-[calc(100dvh-4rem)] lg:grid-cols-[minmax(0,0.92fr)_minmax(520px,1.08fr)]'>
        <div className='relative flex flex-col justify-between px-6 py-12 sm:px-10 lg:px-14 lg:py-16 xl:px-20'>
          <div className='flex items-center justify-between border-b border-white/12 pb-5 text-[10px] font-semibold tracking-[0.2em] text-white/40 uppercase'>
            <span>New API</span>
            <span>{t('Built for teams shipping AI at scale')}</span>
          </div>

          <div className='my-14 max-w-3xl lg:my-10'>
            <div
              data-gsap-reveal
              className='mb-7 text-[11px] font-semibold tracking-[0.2em] text-[#d8ff3e] uppercase'
            >
              {t('The control plane for every AI request')}
            </div>

            <h1
              data-gsap-reveal
              className='text-[clamp(3.25rem,7.2vw,7rem)] leading-[0.88] font-semibold tracking-[-0.075em]'
            >
              {t('Route every AI request with intent')}
            </h1>
            <p
              data-gsap-reveal
              className='mt-8 max-w-xl text-base leading-relaxed text-white/55 md:text-lg'
            >
              {t(
                'Connect models, policies, and multimedia billing in one programmable layer.'
              )}
            </p>

            <div
              data-gsap-reveal
              className='mt-10 flex flex-wrap items-center gap-3'
            >
              {props.isAuthenticated ? (
                <>
                  <Button
                    className='group h-12 rounded-none bg-[#d8ff3e] px-6 text-sm font-semibold text-black hover:bg-[#e5ff7a]'
                    render={<Link to='/dashboard' />}
                  >
                    {t('Go to Dashboard')}
                    <ArrowRight className='ml-1.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
                  </Button>
                  {renderDocsButton()}
                </>
              ) : (
                <>
                  <Button
                    className='group h-12 rounded-none bg-[#d8ff3e] px-6 text-sm font-semibold text-black hover:bg-[#e5ff7a]'
                    render={<Link to='/sign-up' />}
                  >
                    {t('Get Started')}
                    <ArrowRight className='ml-1.5 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
                  </Button>
                  <Button
                    variant='outline'
                    className='h-12 rounded-none border border-white/25 bg-transparent px-6 text-sm font-medium text-white hover:border-white hover:bg-white hover:text-black'
                    render={<Link to='/pricing' />}
                  >
                    {t('View Pricing')}
                  </Button>
                </>
              )}
            </div>
          </div>

          <div className='grid grid-cols-3 border-t border-white/12 pt-5 text-[10px] tracking-[0.14em] text-white/40 uppercase'>
            <span>{t('Route')}</span>
            <span>{t('Monitor')}</span>
            <span>{t('Billing Mode')}</span>
          </div>
        </div>

        <div
          data-gsap-reveal='visual'
          className='relative min-h-[520px] overflow-hidden lg:min-h-full'
        >
          <img
            src='https://images.unsplash.com/photo-1518770660439-4636190af475?auto=format&fit=crop&w=1800&q=88'
            alt={t('AI infrastructure control room')}
            className='absolute inset-0 size-full object-cover grayscale'
          />
          <div className='absolute inset-0 bg-[linear-gradient(90deg,rgba(5,5,7,0.7),transparent_45%),linear-gradient(0deg,rgba(5,5,7,0.86),transparent_55%)]' />
          <div className='absolute inset-0 bg-[#d8ff3e] opacity-[0.09] mix-blend-color' />
          <div className='absolute top-8 right-8 border border-white/20 bg-black/45 px-4 py-3 font-mono text-[10px] text-white/70 backdrop-blur-md'>
            <div className='mb-2 text-[#d8ff3e]'>{t('Live routing')}</div>
            <div>OPENAI → 48%</div>
            <div>GEMINI → 31%</div>
            <div>CLAUDE → 21%</div>
          </div>
          <div className='absolute right-8 bottom-8 left-8 border-t border-white/30 pt-5'>
            <p className='max-w-xl text-2xl leading-tight font-medium tracking-[-0.04em] text-white sm:text-4xl'>
              {t('Every model has a route. Every route has a cost.')}
            </p>
          </div>
        </div>
      </div>
    </section>
  )
}
