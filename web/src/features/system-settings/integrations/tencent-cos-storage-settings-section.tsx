import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useResetForm } from '../hooks/use-reset-form'
import { useUpdateOption } from '../hooks/use-update-option'

function isValidPublicBaseURL(value: string) {
  const trimmed = value.trim()
  if (!trimmed) {
    return true
  }
  try {
    const url = new URL(trimmed)
    return (
      url.protocol === 'https:' &&
      !!url.hostname &&
      !url.username &&
      !url.password &&
      !url.search &&
      !url.hash
    )
  } catch {
    return false
  }
}

const createSchema = (t: (key: string) => string) =>
  z.object({
    'cos_storage.enabled': z.boolean(),
    'cos_storage.secret_id': z.string(),
    'cos_storage.secret_key': z.string(),
    'cos_storage.region': z.string(),
    'cos_storage.bucket': z.string(),
    'cos_storage.prefix': z.string(),
    'cos_storage.public_base_url': z
      .string()
      .refine(
        isValidPublicBaseURL,
        t('Provide a valid HTTPS URL or leave blank')
      ),
    'cos_storage.url_expire_seconds': z
      .number()
      .int()
      .positive(t('URL expiry must be a positive integer')),
  })

type COSStorageFormValues = z.infer<ReturnType<typeof createSchema>>

type TencentCOSStorageSettingsSectionProps = {
  defaultValues: COSStorageFormValues
}

function normalizePrefix(prefix: string) {
  return prefix.trim().replaceAll(/^\/+|\/+$/g, '')
}

function normalizePublicBaseURL(url: string) {
  return url.trim().replaceAll(/\/+$/g, '')
}

export function TencentCOSStorageSettingsSection({
  defaultValues,
}: TencentCOSStorageSettingsSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const form = useForm<COSStorageFormValues>({
    resolver: zodResolver(createSchema(t)),
    defaultValues,
  })

  useResetForm(form, defaultValues)

  const onSubmit = async (values: COSStorageFormValues) => {
    // React Hook Form resolves dotted field names into nested objects.
    // Read both shapes so edits are not lost when defaultValues use flat keys.
    const rawValues = values as unknown as Record<string, unknown>
    const read = <K extends keyof COSStorageFormValues>(key: K) => {
      const flat = rawValues[key]
      if (flat !== undefined) return flat as COSStorageFormValues[K]

      const [group, field] = (key as string).split('.')
      const nested = rawValues[group]
      if (nested && typeof nested === 'object') {
        const value = (nested as Record<string, unknown>)[field]
        if (value !== undefined) return value as COSStorageFormValues[K]
      }

      return defaultValues[key]
    }
    const normalized = {
      'cos_storage.enabled': read('cos_storage.enabled'),
      'cos_storage.secret_id': read('cos_storage.secret_id').trim(),
      'cos_storage.secret_key': read('cos_storage.secret_key').trim(),
      'cos_storage.region': read('cos_storage.region').trim(),
      'cos_storage.bucket': read('cos_storage.bucket').trim(),
      'cos_storage.prefix': normalizePrefix(read('cos_storage.prefix')),
      'cos_storage.public_base_url': normalizePublicBaseURL(
        read('cos_storage.public_base_url')
      ),
      'cos_storage.url_expire_seconds': read('cos_storage.url_expire_seconds'),
    }
    const updates: Array<{ key: string; value: string | boolean | number }> = []

    for (const key of [
      'cos_storage.region',
      'cos_storage.bucket',
      'cos_storage.prefix',
      'cos_storage.public_base_url',
      'cos_storage.url_expire_seconds',
    ] as const) {
      if (normalized[key] !== defaultValues[key]) {
        updates.push({ key, value: normalized[key] })
      }
    }
    for (const key of [
      'cos_storage.secret_id',
      'cos_storage.secret_key',
    ] as const) {
      if (normalized[key]) {
        updates.push({ key, value: normalized[key] })
      }
    }
    if (
      normalized['cos_storage.enabled'] !== defaultValues['cos_storage.enabled']
    ) {
      updates.push({
        key: 'cos_storage.enabled',
        value: normalized['cos_storage.enabled'],
      })
    }

    if (updates.length === 0) {
      toast.info(t('No changes to save'))
      return
    }

    for (const update of updates) {
      await updateOption.mutateAsync(update)
    }
  }

  return (
    <SettingsSection title={t('Tencent Cloud COS Storage')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
            saveLabel='Save COS settings'
          />
          <SettingsSwitchItem>
            <SettingsSwitchContent>
              <FormLabel>{t('Enable Tencent Cloud COS')}</FormLabel>
              <FormDescription>
                {t(
                  'Store platform-uploaded media in COS and generate temporary URLs for upstream providers.'
                )}
              </FormDescription>
            </SettingsSwitchContent>
            <FormField
              control={form.control}
              name='cos_storage.enabled'
              render={({ field }) => (
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              )}
            />
          </SettingsSwitchItem>

          <div className='grid gap-6 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='cos_storage.region'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('COS Region')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='ap-guangzhou'
                      autoComplete='off'
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('For example: ap-guangzhou')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cos_storage.bucket'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('COS Bucket')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='example-1250000000'
                      autoComplete='off'
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Use the full COS bucket name, including the app ID suffix.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cos_storage.secret_id'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('COS SecretId')}</FormLabel>
                  <FormControl>
                    <Input
                      type='password'
                      autoComplete='new-password'
                      placeholder={t(
                        'Leave blank to keep the existing credential'
                      )}
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Only stored server-side and never returned by the settings API.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cos_storage.secret_key'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('COS SecretKey')}</FormLabel>
                  <FormControl>
                    <Input
                      type='password'
                      autoComplete='new-password'
                      placeholder={t(
                        'Leave blank to keep the existing credential'
                      )}
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Only stored server-side and never returned by the settings API.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cos_storage.prefix'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Object Prefix')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder='media'
                      autoComplete='off'
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Objects will be stored below this prefix.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cos_storage.public_base_url'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Public Base URL (Optional)')}</FormLabel>
                  <FormControl>
                    <Input
                      type='url'
                      placeholder='https://demo.darl.cn'
                      autoComplete='off'
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Use your COS custom domain or CDN domain. HTTPS is required; leave blank to use COS presigned URLs.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name='cos_storage.url_expire_seconds'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Presigned URL Expiry (seconds)')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      {...field}
                      onChange={(event) =>
                        field.onChange(event.target.valueAsNumber)
                      }
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Default: 86400 seconds (24 hours).')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
