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

const COS_UPLOAD_PREFIX = 'new-api-uploads'
const COS_PLATFORM_RETENTION_DAYS = 14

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
    cos_storage: z.object({
      enabled: z.boolean(),
      secret_id: z.string(),
      secret_key: z.string(),
      region: z.string(),
      bucket: z.string(),
      prefix: z.string(),
      public_base_url: z
        .string()
        .refine(
          isValidPublicBaseURL,
          t('Provide a valid HTTPS URL or leave blank')
        ),
      url_expire_seconds: z
        .number()
        .int()
        .positive(t('URL expiry must be a positive integer')),
      retention_days: z
        .number()
        .int()
        .min(1, t('File retention must be between 1 and 14 days'))
        .max(
          COS_PLATFORM_RETENTION_DAYS,
          t('File retention must be between 1 and 14 days')
        ),
    }),
  })

type COSStorageFormValues = z.infer<ReturnType<typeof createSchema>>

type COSStorageDefaultValues = {
  'cos_storage.enabled': boolean
  'cos_storage.secret_id': string
  'cos_storage.secret_key': string
  'cos_storage.region': string
  'cos_storage.bucket': string
  'cos_storage.prefix': string
  'cos_storage.public_base_url': string
  'cos_storage.url_expire_seconds': number
  'cos_storage.retention_days': number
}

type TencentCOSStorageSettingsSectionProps = {
  defaultValues: COSStorageDefaultValues
}

function normalizePublicBaseURL(url: string) {
  return url.trim().replaceAll(/\/+$/g, '')
}

export function TencentCOSStorageSettingsSection({
  defaultValues,
}: TencentCOSStorageSettingsSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const formDefaults: COSStorageFormValues = {
    cos_storage: {
      enabled: defaultValues['cos_storage.enabled'],
      secret_id: defaultValues['cos_storage.secret_id'],
      secret_key: defaultValues['cos_storage.secret_key'],
      region: defaultValues['cos_storage.region'],
      bucket: defaultValues['cos_storage.bucket'],
      prefix: defaultValues['cos_storage.prefix'],
      public_base_url: defaultValues['cos_storage.public_base_url'],
      url_expire_seconds: defaultValues['cos_storage.url_expire_seconds'],
      retention_days: defaultValues['cos_storage.retention_days'],
    },
  }
  const form = useForm<COSStorageFormValues>({
    resolver: zodResolver(createSchema(t)),
    defaultValues: formDefaults,
  })

  useResetForm(form, formDefaults)

  const onSubmit = async (values: COSStorageFormValues) => {
    const current = values.cos_storage
    const normalized = {
      'cos_storage.enabled': current.enabled,
      'cos_storage.secret_id': current.secret_id.trim(),
      'cos_storage.secret_key': current.secret_key.trim(),
      'cos_storage.region': current.region.trim(),
      'cos_storage.bucket': current.bucket.trim(),
      'cos_storage.prefix': COS_UPLOAD_PREFIX,
      'cos_storage.public_base_url': normalizePublicBaseURL(
        current.public_base_url
      ),
      'cos_storage.url_expire_seconds': current.url_expire_seconds,
      'cos_storage.retention_days': current.retention_days,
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

    if (
      updates.length > 0 &&
      !updates.some((update) => update.key === 'cos_storage.retention_days')
    ) {
      updates.push({
        key: 'cos_storage.retention_days',
        value: normalized['cos_storage.retention_days'],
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
                      placeholder={COS_UPLOAD_PREFIX}
                      autoComplete='off'
                      {...field}
                      readOnly
                      disabled
                      value={COS_UPLOAD_PREFIX}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Files are stored under new-api-uploads/platform/ so COS lifecycle rules can clean them up safely.'
                    )}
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
            <FormField
              control={form.control}
              name='cos_storage.retention_days'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Platform File Retention (days)')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={COS_PLATFORM_RETENTION_DAYS}
                      {...field}
                      onChange={(event) =>
                        field.onChange(event.target.valueAsNumber)
                      }
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Choose 1 to 14 days. COS deletes files asynchronously; your bucket-level 14-day rule remains the maximum retention.'
                    )}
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
