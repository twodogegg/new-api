/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState, type ReactNode } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { PageFooterProvider } from '@/components/layout/components/page-footer'
import { api } from '@/lib/api'

import { PromptHistory } from '..'

const SESSION_TOTAL = 45

function sessionFixture(index: number) {
  return {
    id: index,
    session_id: `user:1/token:2/client:session-${index}`,
    user_id: 1,
    token_id: 2,
    username: 'admin',
    model_name: 'deepseek-v4.1-flash',
    source: 'client',
    title: `prompt session ${index}`,
    request_count: index + 1,
    user_turn_count: 2,
    input_tokens: 1200,
    output_tokens: 340,
    status: 'success',
    started_at: 1_760_000_000 + index,
    ended_at: 1_760_000_120 + index,
    created_at: 1_760_000_000 + index,
    updated_at: 1_760_000_120 + index,
  }
}

const SESSION_DETAIL = {
  session: sessionFixture(1),
  requests: [
    {
      id: 101,
      session_id: 1,
      request_id: 'req-101',
      username: 'admin',
      endpoint: '/v1/chat/completions',
      model_name: 'deepseek-v4.1-flash',
      method: 'POST',
      raw_body: '',
      raw_body_truncated: false,
      prompt_summary: 'first user prompt',
      new_prompt_summary: 'first user prompt',
      user_turn_count: 1,
      new_user_turn_count: 1,
      input_tokens: 800,
      output_tokens: 120,
      status: 'success',
      created_at: 1_760_000_001,
    },
  ],
}

function FooterHost(props: { children: ReactNode }) {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  return (
    <PageFooterProvider container={container}>
      {props.children}
      <div ref={setContainer} data-testid='page-footer' />
    </PageFooterProvider>
  )
}

function Fixture() {
  return (
    <FooterHost>
      <PromptHistory />
    </FooterHost>
  )
}

type SessionParams = { p?: number; page_size?: number; search?: string }

function mockApi(options: { items?: unknown[] } = {}) {
  const sessionCalls: SessionParams[] = []
  vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    if (url === '/api/prompt-history/config') {
      return {
        data: { success: true, data: { enabled: true } },
      } as never
    }
    if (url === '/api/request-record/lookup') {
      return {
        data: {
          success: true,
          data: { record: null, snapshots: [], media: [] },
        },
      } as never
    }
    if (url === '/api/prompt-history/sessions') {
      sessionCalls.push((config?.params ?? {}) as SessionParams)
      const items =
        options.items ??
        Array.from({ length: 20 }, (_, index) => sessionFixture(index + 1))
      return {
        data: { success: true, data: { items, total: SESSION_TOTAL } },
      } as never
    }
    if (url === '/api/prompt-history/sessions/1') {
      return {
        data: { success: true, data: SESSION_DETAIL },
      } as never
    }
    if (url === '/api/prompt-history/requests/101') {
      return {
        data: {
          success: true,
          data: {
            request: {
              ...SESSION_DETAIL.requests[0],
              raw_body: '{"model":"deepseek-v4.1-flash"}',
            },
          },
        },
      } as never
    }
    throw new Error(`unexpected request: ${String(url)}`)
  })
  return { sessionCalls }
}

async function renderPromptHistory(initialEntry: string) {
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const logs = createRoute({
    getParentRoute: () => auth,
    path: '/usage-logs/$section',
    component: Fixture,
    validateSearch: (search: Record<string, unknown>) => search,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([logs])]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
  })
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByRole('button', { name: 'Search' })
  return router
}

beforeEach(() => {
  window.localStorage.clear()
})

afterEach(() => {
  vi.restoreAllMocks()
})

it('applies the search keyword and returns to the first page', async () => {
  const { sessionCalls } = mockApi()
  const router = await renderPromptHistory(
    '/usage-logs/prompt?page=2&promptSearch=legacy'
  )
  await waitFor(() =>
    expect(sessionCalls.at(-1)).toMatchObject({ p: 2, search: 'legacy' })
  )

  const user = userEvent.setup()
  const input = screen.getByRole('textbox', { name: 'Search prompt sessions' })
  await user.clear(input)
  await user.type(input, '林墨')
  await user.click(screen.getByRole('button', { name: 'Search' }))

  await waitFor(() =>
    expect(router.state.location.search).toMatchObject({
      promptSearch: '林墨',
    })
  )
  expect(router.state.location.search).not.toHaveProperty('page')
  await waitFor(() =>
    expect(sessionCalls.at(-1)).toMatchObject({ p: 1, search: '林墨' })
  )
})

it('pages through sessions from the footer pagination', async () => {
  const { sessionCalls } = mockApi()
  const router = await renderPromptHistory('/usage-logs/prompt')
  await waitFor(() => expect(sessionCalls.at(-1)).toMatchObject({ p: 1 }))

  const user = userEvent.setup()
  const footer = screen.getByTestId('page-footer')
  expect(within(footer).getByText('45')).toBeVisible()
  await user.click(
    await within(footer).findByRole('button', { name: 'Go to next page' })
  )

  await waitFor(() =>
    expect(router.state.location.search).toMatchObject({ page: 2 })
  )
  await waitFor(() => expect(sessionCalls.at(-1)).toMatchObject({ p: 2 }))
})

it('opens session details and lazily loads the raw request body', async () => {
  mockApi()
  await renderPromptHistory('/usage-logs/prompt')
  const user = userEvent.setup()

  const [details] = await screen.findAllByRole('button', { name: 'Details' })
  await user.click(details)
  const dialog = await screen.findByRole('dialog', {
    name: 'Prompt session details',
  })
  expect(await within(dialog).findByText('first user prompt')).toBeVisible()

  await user.click(
    within(dialog).getByRole('button', { name: 'View raw JSON' })
  )
  await waitFor(() =>
    expect(
      within(dialog).getByText(/"model": "deepseek-v4\.1-flash"/)
    ).toBeVisible()
  )
})

it('opens the matching request recording from a prompt session', async () => {
  mockApi()
  await renderPromptHistory('/usage-logs/prompt')
  const user = userEvent.setup()
  const [details] = await screen.findAllByRole('button', { name: 'Details' })
  await user.click(details)
  const dialog = await screen.findByRole('dialog', {
    name: 'Prompt session details',
  })
  await user.click(
    await within(dialog).findByRole('button', { name: 'Request details' })
  )
  expect(
    await screen.findByText(
      'Recording may have been disabled when this request was made.'
    )
  ).toBeVisible()
  expect(api.get).toHaveBeenCalledWith('/api/request-record/lookup', {
    params: { request_id: 'req-101', user_id: 1 },
  })
})

it('explains how to populate an empty history', async () => {
  mockApi({ items: [] })
  await renderPromptHistory('/usage-logs/prompt')

  expect(await screen.findByText('No prompt sessions')).toBeVisible()
  expect(
    screen.getByText(
      'Prompt requests will appear here after they are captured.'
    )
  ).toBeVisible()
})
