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
import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, FileText, RotateCcw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { formatTimestampToDate } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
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
  ackEnterpriseBill,
  generateEnterpriseBill,
  getEnterpriseBill,
  listEnterpriseBills,
} from '@/features/enterprise/api'
import type { EnterpriseBill } from '@/features/enterprise/types'

function formatCnyCents(value: number): string {
  return `¥${(value / 100).toFixed(2)}`
}

export function EnterpriseBillsSection() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [cmpAccountId, setCmpAccountId] = useState('')
  const [selectedBill, setSelectedBill] = useState<EnterpriseBill | null>(null)

  const billsQuery = useQuery({
    queryKey: ['enterprise-bills-admin', cmpAccountId],
    queryFn: () => listEnterpriseBills(cmpAccountId.trim()),
  })

  const detailQuery = useQuery({
    queryKey: ['enterprise-bill-detail', selectedBill?.id],
    queryFn: () => getEnterpriseBill(selectedBill!.id),
    enabled: !!selectedBill,
  })

  const generateMutation = useMutation({
    mutationFn: (payload?: { bill?: EnterpriseBill; regenerate?: boolean }) =>
      generateEnterpriseBill({
        cmp_account_id: cmpAccountId.trim() || undefined,
        period_start: payload?.bill?.period_start,
        period_end: payload?.bill?.period_end,
        void_and_regenerate: payload?.regenerate,
      }),
    onSuccess: (result) => {
      if (!result.success) {
        toast.error(result.message || t('Failed to generate enterprise bill'))
        return
      }
      toast.success(t('Enterprise bill generated'))
      queryClient.invalidateQueries({ queryKey: ['enterprise-bills-admin'] })
    },
  })

  const ackMutation = useMutation({
    mutationFn: ackEnterpriseBill,
    onSuccess: (result) => {
      if (!result.success) {
        toast.error(result.message || t('Failed to acknowledge enterprise bill'))
        return
      }
      toast.success(t('Enterprise bill acknowledged'))
      queryClient.invalidateQueries({ queryKey: ['enterprise-bills-admin'] })
    },
  })

  const bills = billsQuery.data?.data || []
  const details = detailQuery.data?.data?.details || []

  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle>{t('Enterprise Bills')}</CardTitle>
        </CardHeader>
        <CardContent className='space-y-4'>
          <div className='flex flex-col gap-3 sm:flex-row sm:items-end'>
            <div className='space-y-1.5'>
              <Label>{t('CMP Account ID')}</Label>
              <Input
                value={cmpAccountId}
                onChange={(e) => setCmpAccountId(e.target.value)}
                placeholder={t('Filter by CMP account')}
              />
            </div>
            <Button type='button' onClick={() => generateMutation.mutate({})}>
              <FileText className='size-4' />
              {t('Generate latest closed period')}
            </Button>
          </div>

          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>ID</TableHead>
                <TableHead>{t('Account')}</TableHead>
                <TableHead>{t('Period')}</TableHead>
                <TableHead>{t('Status')}</TableHead>
                <TableHead>{t('Total Amount')}</TableHead>
                <TableHead>{t('Total Tokens')}</TableHead>
                <TableHead>{t('Acked At')}</TableHead>
                <TableHead>{t('Actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {bills.map((bill) => (
                <TableRow key={bill.id}>
                  <TableCell>{bill.id}</TableCell>
                  <TableCell>#{bill.enterprise_account_id}</TableCell>
                  <TableCell className='font-mono text-xs'>
                    {formatTimestampToDate(bill.period_start)} -{' '}
                    {formatTimestampToDate(bill.period_end)}
                  </TableCell>
                  <TableCell>
                    <StatusBadge
                      label={t(bill.status)}
                      variant={bill.status === 'acked' ? 'success' : 'warning'}
                      copyable={false}
                    />
                  </TableCell>
                  <TableCell>{formatCnyCents(bill.total_amount_cents)}</TableCell>
                  <TableCell>{bill.total_tokens.toLocaleString()}</TableCell>
                  <TableCell>{formatTimestampToDate(bill.acked_at)}</TableCell>
                  <TableCell>
                    <div className='flex gap-1'>
                      <Button
                        type='button'
                        variant='ghost'
                        size='sm'
                        onClick={() => setSelectedBill(bill)}
                      >
                        <FileText className='size-4' />
                        {t('Details')}
                      </Button>
                      <Button
                        type='button'
                        variant='ghost'
                        size='sm'
                        disabled={bill.status === 'acked'}
                        onClick={() => ackMutation.mutate(bill.id)}
                      >
                        <Check className='size-4' />
                        {t('Ack')}
                      </Button>
                      <Button
                        type='button'
                        variant='ghost'
                        size='sm'
                        disabled={bill.status === 'acked'}
                        onClick={() =>
                          generateMutation.mutate({
                            bill,
                            regenerate: true,
                          })
                        }
                      >
                        <RotateCcw className='size-4' />
                        {t('Recalculate')}
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      <Dialog
        open={!!selectedBill}
        onOpenChange={(open) => !open && setSelectedBill(null)}
      >
        <DialogContent className='sm:max-w-3xl'>
          <DialogHeader>
            <DialogTitle>{t('Enterprise Bill Details')}</DialogTitle>
          </DialogHeader>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('Model')}</TableHead>
                <TableHead>{t('Type')}</TableHead>
                <TableHead>{t('Input Tokens')}</TableHead>
                <TableHead>{t('Output Tokens')}</TableHead>
                <TableHead>{t('Total Tokens')}</TableHead>
                <TableHead>{t('Amount')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {details.map((detail) => (
                <TableRow key={detail.id}>
                  <TableCell className='font-mono text-xs'>
                    {detail.model_name}
                  </TableCell>
                  <TableCell>{t(detail.tariff_kind)}</TableCell>
                  <TableCell>{detail.input_tokens.toLocaleString()}</TableCell>
                  <TableCell>{detail.output_tokens.toLocaleString()}</TableCell>
                  <TableCell>{detail.total_tokens.toLocaleString()}</TableCell>
                  <TableCell>{formatCnyCents(detail.amount_cents)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </DialogContent>
      </Dialog>
    </>
  )
}
