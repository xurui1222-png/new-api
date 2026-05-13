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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Ban } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatTimestampToDate } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { StatusBadge } from '@/components/status-badge'
import {
  createEnterpriseTariff,
  disableEnterpriseTariff,
  getEnterpriseAccount,
  listEnterpriseTariffs,
} from '@/features/enterprise/api'
import type {
  EnterpriseTariffKind,
  EnterpriseTariffStatus,
} from '@/features/enterprise/types'

function centsToYuan(value: number): string {
  return `¥${(value / 100).toFixed(2)}`
}

function yuanToCents(value: string): number {
  const yuan = Number(value)
  return Number.isFinite(yuan) ? Math.round(yuan * 100) : 0
}

function getTariffKindLabel(
  kind: EnterpriseTariffKind,
  t: (key: string) => string
) {
  if (kind === 'paygo') return t('Pay as you go')
  return t('Prepaid package')
}

function getTariffStatusLabel(
  status: EnterpriseTariffStatus,
  t: (key: string) => string
) {
  switch (status) {
    case 'enabled':
      return t('Enabled')
    case 'pending':
      return t('Pending')
    case 'active':
      return t('Active')
    case 'disabled':
      return t('Disabled')
    case 'expired':
      return t('Expired')
    default:
      return status
  }
}

export function EnterpriseTariffsSection() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [cmpAccountId, setCmpAccountId] = useState('')
  const [modelName, setModelName] = useState('')
  const [kind, setKind] = useState<EnterpriseTariffKind>('paygo')
  const [status, setStatus] = useState<EnterpriseTariffStatus>('enabled')
  const [packageTokens, setPackageTokens] = useState('')
  const [inputPrice, setInputPrice] = useState('')
  const [outputPrice, setOutputPrice] = useState('')
  const [overagePrice, setOveragePrice] = useState('')
  const trimmedCmpAccountId = cmpAccountId.trim()

  useEffect(() => {
    if (kind === 'paygo') {
      setStatus('enabled')
      setPackageTokens('')
      setOveragePrice('')
      return
    }
    setStatus((current) =>
      current === 'pending' || current === 'active' ? current : 'pending'
    )
    setInputPrice('')
    setOutputPrice('')
  }, [kind])

  const accountQuery = useQuery({
    queryKey: ['enterprise-account-for-tariff', trimmedCmpAccountId],
    queryFn: () => getEnterpriseAccount(trimmedCmpAccountId, { silent: true }),
    enabled: !!trimmedCmpAccountId,
  })

  const tariffsQuery = useQuery({
    queryKey: [
      'enterprise-tariffs-admin',
      trimmedCmpAccountId,
      accountQuery.data?.success,
    ],
    queryFn: () => {
      if (trimmedCmpAccountId && accountQuery.data?.success === false) {
        return Promise.resolve({ success: true, data: [] })
      }
      return listEnterpriseTariffs(trimmedCmpAccountId, { silent: true })
    },
    enabled: !trimmedCmpAccountId || accountQuery.data !== undefined,
  })

  const authorizedModelOptions = useMemo(() => {
    return (accountQuery.data?.data?.models || []).sort().map((model) => ({
      label: model,
      value: model,
    }))
  }, [accountQuery.data?.data?.models])

  useEffect(() => {
    if (
      modelName &&
      authorizedModelOptions.length > 0 &&
      !authorizedModelOptions.some((option) => option.value === modelName)
    ) {
      setModelName('')
    }
  }, [authorizedModelOptions, modelName])

  const createMutation = useMutation({
    mutationFn: () =>
      createEnterpriseTariff({
        cmp_account_id: cmpAccountId.trim(),
        model_name: modelName.trim(),
        kind,
        status,
        currency: 'CNY',
        package_tokens: kind === 'prepaid' ? Number(packageTokens) || 0 : 0,
        input_price_cents: kind === 'paygo' ? yuanToCents(inputPrice) : 0,
        output_price_cents: kind === 'paygo' ? yuanToCents(outputPrice) : 0,
        overage_price_cents: kind === 'prepaid' ? yuanToCents(overagePrice) : 0,
      }),
    onSuccess: (result) => {
      if (!result.success) {
        toast.error(result.message || t('Failed to create enterprise tariff'))
        return
      }
      toast.success(t('Enterprise tariff created'))
      setModelName('')
      setPackageTokens('')
      setInputPrice('')
      setOutputPrice('')
      setOveragePrice('')
      queryClient.invalidateQueries({ queryKey: ['enterprise-tariffs-admin'] })
    },
  })

  const disableMutation = useMutation({
    mutationFn: disableEnterpriseTariff,
    onSuccess: (result) => {
      if (!result.success) {
        toast.error(result.message || t('Failed to disable enterprise tariff'))
        return
      }
      toast.success(t('Enterprise tariff disabled'))
      queryClient.invalidateQueries({ queryKey: ['enterprise-tariffs-admin'] })
    },
  })

  const tariffs = tariffsQuery.data?.data || []
  const cmpAccountMissing =
    !!trimmedCmpAccountId && accountQuery.data?.success === false
  const canCreate =
    !!trimmedCmpAccountId &&
    !!modelName.trim() &&
    accountQuery.data?.success === true &&
    authorizedModelOptions.length > 0

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Enterprise Tariffs')}</CardTitle>
      </CardHeader>
      <CardContent className='space-y-4'>
        <div className='grid gap-3 md:grid-cols-4'>
          <div className='space-y-1.5 md:col-span-2'>
            <Label>{t('CMP Account ID')}</Label>
            <Input
              value={cmpAccountId}
              onChange={(e) => setCmpAccountId(e.target.value)}
              placeholder='cmp_xxx'
            />
            {cmpAccountMissing && (
              <p className='text-muted-foreground text-xs'>
                {t(
                  'CMP account not found. Save enterprise configuration first.'
                )}
              </p>
            )}
          </div>
          <div className='space-y-1.5 md:col-span-2'>
            <Label>{t('Model')}</Label>
            <Select
              value={modelName}
              onValueChange={(value) => value && setModelName(value)}
              disabled={
                !trimmedCmpAccountId || authorizedModelOptions.length === 0
              }
            >
              <SelectTrigger className='w-full'>
                <SelectValue placeholder={t('Select authorized model')} />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {authorizedModelOptions.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {option.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            {trimmedCmpAccountId &&
              accountQuery.data?.success === true &&
              authorizedModelOptions.length === 0 && (
                <p className='text-muted-foreground text-xs'>
                  {t(
                    'No authorized models. Grant models in the user enterprise configuration first.'
                  )}
                </p>
              )}
          </div>
          <div className='space-y-1.5'>
            <Label>{t('Tariff Type')}</Label>
            <Select
              value={kind}
              onValueChange={(value) =>
                value && setKind(value as EnterpriseTariffKind)
              }
            >
              <SelectTrigger className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value='paygo'>{t('Pay as you go')}</SelectItem>
                  <SelectItem value='prepaid'>
                    {t('Prepaid package')}
                  </SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </div>
          <div className='space-y-1.5'>
            <Label>{t('Status')}</Label>
            <Select
              value={status}
              disabled={kind === 'paygo'}
              onValueChange={(value) =>
                value && setStatus(value as EnterpriseTariffStatus)
              }
            >
              <SelectTrigger className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {kind === 'paygo' ? (
                    <SelectItem value='enabled'>{t('Enabled')}</SelectItem>
                  ) : (
                    <>
                      <SelectItem value='pending'>{t('Pending')}</SelectItem>
                      <SelectItem value='active'>{t('Active')}</SelectItem>
                    </>
                  )}
                </SelectGroup>
              </SelectContent>
            </Select>
          </div>
          {kind === 'prepaid' && (
            <>
              <div className='space-y-1.5'>
                <Label>{t('Package Tokens')}</Label>
                <Input
                  type='number'
                  min='0'
                  value={packageTokens}
                  onChange={(e) => setPackageTokens(e.target.value)}
                />
              </div>
              <div className='space-y-1.5'>
                <Label>{t('Overage Price (CNY/M tokens)')}</Label>
                <Input
                  type='number'
                  min='0'
                  step='0.01'
                  value={overagePrice}
                  onChange={(e) => setOveragePrice(e.target.value)}
                />
              </div>
            </>
          )}
          {kind === 'paygo' && (
            <>
              <div className='space-y-1.5'>
                <Label>{t('Input Price (CNY/M tokens)')}</Label>
                <Input
                  type='number'
                  min='0'
                  step='0.01'
                  value={inputPrice}
                  onChange={(e) => setInputPrice(e.target.value)}
                />
              </div>
              <div className='space-y-1.5'>
                <Label>{t('Output Price (CNY/M tokens)')}</Label>
                <Input
                  type='number'
                  min='0'
                  step='0.01'
                  value={outputPrice}
                  onChange={(e) => setOutputPrice(e.target.value)}
                />
              </div>
            </>
          )}
          <div className='flex items-end'>
            <Button
              type='button'
              onClick={() => createMutation.mutate()}
              disabled={!canCreate || createMutation.isPending}
            >
              <Plus className='size-4' />
              {t('Create')}
            </Button>
          </div>
        </div>

        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>ID</TableHead>
              <TableHead>{t('Account')}</TableHead>
              <TableHead>{t('Model')}</TableHead>
              <TableHead>{t('Type')}</TableHead>
              <TableHead>{t('Status')}</TableHead>
              <TableHead>{t('Usage')}</TableHead>
              <TableHead>{t('Prices')}</TableHead>
              <TableHead>{t('Expires At')}</TableHead>
              <TableHead>{t('Actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {tariffs.map((tariff) => (
              <TableRow key={tariff.id}>
                <TableCell>{tariff.id}</TableCell>
                <TableCell>#{tariff.enterprise_account_id}</TableCell>
                <TableCell className='font-mono text-xs'>
                  {tariff.model_name}
                </TableCell>
                <TableCell>{getTariffKindLabel(tariff.kind, t)}</TableCell>
                <TableCell>
                  <StatusBadge
                    label={getTariffStatusLabel(tariff.status, t)}
                    variant={
                      tariff.status === 'disabled' ? 'warning' : 'success'
                    }
                    copyable={false}
                  />
                </TableCell>
                <TableCell>
                  {tariff.used_tokens.toLocaleString()} /{' '}
                  {tariff.package_tokens.toLocaleString()}
                </TableCell>
                <TableCell className='font-mono text-xs'>
                  {tariff.kind === 'paygo'
                    ? `${centsToYuan(tariff.input_price_cents)} / ${centsToYuan(tariff.output_price_cents)}`
                    : centsToYuan(tariff.overage_price_cents)}
                </TableCell>
                <TableCell>
                  {formatTimestampToDate(tariff.expires_at)}
                </TableCell>
                <TableCell>
                  <Button
                    type='button'
                    variant='ghost'
                    size='sm'
                    disabled={tariff.status === 'disabled'}
                    onClick={() => disableMutation.mutate(tariff.id)}
                  >
                    <Ban className='size-4' />
                    {t('Disable')}
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  )
}
