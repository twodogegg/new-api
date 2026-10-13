/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { beforeEach, expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { TencentCOSStorageSettingsSection } from '../tencent-cos-storage-settings-section'

const defaultValues = {
  'cos_storage.enabled': false,
  'cos_storage.secret_id': '',
  'cos_storage.secret_key': '',
  'cos_storage.region': '',
  'cos_storage.bucket': '',
  'cos_storage.prefix': 'new-api-uploads',
  'cos_storage.public_base_url': '',
  'cos_storage.url_expire_seconds': 86400,
  'cos_storage.retention_days': 14,
}

function Fixture() {
  const [actionsContainer, setActionsContainer] =
    useState<HTMLDivElement | null>(null)
  return (
    <>
      <div ref={setActionsContainer} />
      <SettingsPageProvider actionsContainer={actionsContainer}>
        <TencentCOSStorageSettingsSection defaultValues={defaultValues} />
      </SettingsPageProvider>
    </>
  )
}

function renderSettings() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <Fixture />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  vi.spyOn(api, 'put').mockResolvedValue({ data: { success: true } })
})

test('uses the fixed platform upload prefix and exposes a bounded retention setting', () => {
  renderSettings()

  const prefix = screen.getByRole('textbox', { name: 'Object Prefix' })
  expect(prefix).toHaveValue('new-api-uploads')
  expect(prefix).toBeDisabled()

  const retention = screen.getByRole('spinbutton', {
    name: 'Platform File Retention (days)',
  })
  expect(retention).toHaveValue(14)
  expect(retention).toHaveAttribute('min', '1')
  expect(retention).toHaveAttribute('max', '14')
})

test('saves the retention rule after other COS settings', async () => {
  const user = userEvent.setup()
  renderSettings()

  await user.type(
    screen.getByRole('textbox', { name: 'COS Region' }),
    'ap-guangzhou'
  )
  await user.type(
    screen.getByRole('textbox', { name: 'COS Bucket' }),
    'example-1250000000'
  )
  fireEvent.change(
    screen.getByRole('spinbutton', { name: 'Platform File Retention (days)' }),
    { target: { value: '3' } }
  )
  await user.click(screen.getByRole('button', { name: 'Save COS settings' }))

  await waitFor(() => expect(api.put).toHaveBeenCalledTimes(3))
  expect(api.put).toHaveBeenNthCalledWith(1, '/api/option/', {
    key: 'cos_storage.region',
    value: 'ap-guangzhou',
  })
  expect(api.put).toHaveBeenNthCalledWith(2, '/api/option/', {
    key: 'cos_storage.bucket',
    value: 'example-1250000000',
  })
  expect(api.put).toHaveBeenNthCalledWith(3, '/api/option/', {
    key: 'cos_storage.retention_days',
    value: 3,
  })
})

test('rejects a retention period above the COS safety limit', async () => {
  const user = userEvent.setup()
  renderSettings()

  fireEvent.change(
    screen.getByRole('spinbutton', { name: 'Platform File Retention (days)' }),
    { target: { value: '15' } }
  )
  await user.click(screen.getByRole('button', { name: 'Save COS settings' }))

  await waitFor(() =>
    expect(
      screen.getByText('File retention must be between 1 and 14 days')
    ).toBeVisible()
  )
  expect(api.put).not.toHaveBeenCalled()
})
