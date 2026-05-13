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
import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Building2, Save } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { MultiSelect } from '@/components/multi-select'
import { StatusBadge } from '@/components/status-badge'
import {
  closeEnterpriseAccount,
  getAdminUserModels,
  getEnterpriseAccount,
  listEnterpriseTariffs,
  openEnterpriseAccount,
  updateEnterpriseAccountModels,
} from '@/features/enterprise/api'
import type { EnterpriseTariff } from '@/features/enterprise/types'
import type { User } from '../types'

type EnterpriseUserPanelProps = {
  user: User
  onSuccess: () => Promise<void> | void
}

function yuanToCents(value: string): number {
  const yuan = Number(value)
  return Number.isFinite(yuan) ? Math.round(yuan * 100) : 0
}

function centsToYuan(value?: number): string {
  if (!value) return ''
  return (value / 100).toFixed(2)
}

function isTariffEffective(tariff: EnterpriseTariff): boolean {
  const now = Math.floor(Date.now() / 1000)
  const notExpired = !tariff.expires_at || tariff.expires_at > now
  if (!notExpired) return false
  if (tariff.kind === 'paygo') return tariff.status === 'enabled'
  return tariff.status === 'pending' || tariff.status === 'active'
}

export function EnterpriseUserPanel(props: EnterpriseUserPanelProps) {
  const { t } = useTranslation()
  const account = props.user.enterprise_account
  const [enabled, setEnabled] = useState(!!account)
  const [cmpAccountId, setCmpAccountId] = useState(
    account?.cmp_account_id || ''
  )
  const [virtualId, setVirtualId] = useState(account?.virtual_id || '')
  const [enterpriseUserId, setEnterpriseUserId] = useState(
    account?.enterprise_user_id || ''
  )
  const [gracePeriodDays, setGracePeriodDays] = useState(
    String(account?.grace_period_days || 3)
  )
  const [overageLimitYuan, setOverageLimitYuan] = useState(
    centsToYuan(account?.overage_limit_cents)
  )
  const [models, setModels] = useState<string[]>([])
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    setEnabled(!!account)
    setCmpAccountId(account?.cmp_account_id || '')
    setVirtualId(account?.virtual_id || '')
    setEnterpriseUserId(account?.enterprise_user_id || '')
    setGracePeriodDays(String(account?.grace_period_days || 3))
    setOverageLimitYuan(centsToYuan(account?.overage_limit_cents))
  }, [account])

  const savedCmpId = account?.cmp_account_id || ''

  const { data: accountDetail } = useQuery({
    queryKey: ['enterprise-account', savedCmpId],
    queryFn: () => getEnterpriseAccount(savedCmpId, { silent: true }),
    enabled: !!savedCmpId,
  })

  const { data: userModels } = useQuery({
    queryKey: ['admin-user-models', props.user.id],
    queryFn: () => getAdminUserModels(props.user.id),
    enabled: enabled,
    staleTime: 5 * 60 * 1000,
  })

  const { data: tariffsData } = useQuery({
    queryKey: ['enterprise-tariffs', savedCmpId],
    queryFn: () => listEnterpriseTariffs(savedCmpId, { silent: true }),
    enabled: !!savedCmpId,
  })

  useEffect(() => {
    if (accountDetail?.success && accountDetail.data?.models) {
      setModels(accountDetail.data.models)
    }
  }, [accountDetail])

  const tariffModels = useMemo(() => {
    const result = new Set<string>()
    for (const tariff of tariffsData?.data || []) {
      if (isTariffEffective(tariff)) result.add(tariff.model_name)
    }
    return result
  }, [tariffsData])

  const modelOptions = useMemo(() => {
    const all = new Set([...(userModels?.data || []), ...models])
    return [...all].sort().map((model) => ({ label: model, value: model }))
  }, [models, userModels])

  const handleSave = async () => {
    setSubmitting(true)
    try {
      if (!enabled) {
        if (account?.cmp_account_id) {
          const result = await closeEnterpriseAccount(account.cmp_account_id)
          if (!result.success) throw new Error(result.message)
        }
        toast.success(t('Enterprise account disabled'))
        await props.onSuccess()
        return
      }

      if (!cmpAccountId.trim()) {
        toast.error(t('CMP Account ID is required'))
        return
      }

      const opened = await openEnterpriseAccount({
        user_id: props.user.id,
        cmp_account_id: cmpAccountId.trim(),
        virtual_id: virtualId.trim(),
        enterprise_user_id: enterpriseUserId.trim(),
        grace_period_days: Number(gracePeriodDays) || 3,
        overage_limit_cents: yuanToCents(overageLimitYuan),
      })
      if (!opened.success) throw new Error(opened.message)

      const grants = await updateEnterpriseAccountModels(
        cmpAccountId.trim(),
        models
      )
      if (!grants.success) throw new Error(grants.message)

      toast.success(t('Enterprise configuration saved'))
      await props.onSuccess()
    } catch (error) {
      toast.error(
        error instanceof Error
          ? error.message
          : t('Failed to save enterprise configuration')
      )
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <section className='space-y-4 rounded-lg border p-3 sm:p-4'>
      <div className='flex items-center justify-between gap-3'>
        <div className='flex min-w-0 items-center gap-2'>
          <Building2 className='text-muted-foreground size-4' />
          <div className='min-w-0'>
            <h3 className='text-sm font-medium'>
              {t('Enterprise Configuration')}
            </h3>
            <p className='text-muted-foreground text-xs'>
              {t('Manage CMP identity, limits, and enterprise model grants')}
            </p>
          </div>
        </div>
        <Switch checked={enabled} onCheckedChange={setEnabled} />
      </div>

      {enabled && (
        <div className='grid gap-3 sm:grid-cols-2'>
          <div className='space-y-1.5'>
            <Label>{t('CMP Account ID')}</Label>
            <Input
              value={cmpAccountId}
              onChange={(e) => setCmpAccountId(e.target.value)}
              placeholder='cmp_xxx'
            />
          </div>
          <div className='space-y-1.5'>
            <Label>{t('Virtual ID')}</Label>
            <Input
              value={virtualId}
              onChange={(e) => setVirtualId(e.target.value)}
            />
          </div>
          <div className='space-y-1.5'>
            <Label>{t('Enterprise User ID')}</Label>
            <Input
              value={enterpriseUserId}
              onChange={(e) => setEnterpriseUserId(e.target.value)}
            />
          </div>
          <div className='space-y-1.5'>
            <Label>{t('Grace Period Days')}</Label>
            <Input
              type='number'
              min='0'
              value={gracePeriodDays}
              onChange={(e) => setGracePeriodDays(e.target.value)}
            />
          </div>
          <div className='space-y-1.5 sm:col-span-2'>
            <Label>{t('Overage Limit (CNY)')}</Label>
            <Input
              type='number'
              min='0'
              step='0.01'
              value={overageLimitYuan}
              onChange={(e) => setOverageLimitYuan(e.target.value)}
            />
            <p className='text-muted-foreground text-xs'>
              {t('0 means unlimited')}. {t('Current overage')}: ¥
              {((account?.current_overage_cents || 0) / 100).toFixed(2)}
            </p>
          </div>
          <div className='space-y-2 sm:col-span-2'>
            <Label>{t('Enterprise Model Grants')}</Label>
            <MultiSelect
              options={modelOptions}
              selected={models}
              onChange={setModels}
              placeholder={t('Select authorized models')}
            />
            <div className='flex flex-wrap gap-1.5'>
              {models.map((model) => {
                const callable = tariffModels.has(model)
                return (
                  <StatusBadge
                    key={model}
                    label={
                      callable
                        ? `${model} · ${t('Callable')}`
                        : `${model} · ${t('Missing tariff')}`
                    }
                    variant={callable ? 'success' : 'warning'}
                    size='sm'
                    copyable={false}
                  />
                )
              })}
            </div>
          </div>
        </div>
      )}

      <div className='flex justify-end'>
        <Button type='button' onClick={handleSave} disabled={submitting}>
          <Save className='size-4' />
          {submitting ? t('Saving...') : t('Save enterprise settings')}
        </Button>
      </div>
    </section>
  )
}
