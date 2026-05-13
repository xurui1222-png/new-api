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
import { api } from '@/lib/api'
import type {
  ApiResponse,
  EnterpriseAccount,
  EnterpriseAccountDetail,
  EnterpriseBill,
  EnterpriseBillDetailResponse,
  EnterpriseBillPayload,
  EnterpriseOpenAccountPayload,
  EnterpriseTariff,
  EnterpriseTariffPayload,
} from './types'

function idempotencyHeaders() {
  const key =
    typeof crypto !== 'undefined' && 'randomUUID' in crypto
      ? crypto.randomUUID()
      : `web-${Date.now()}-${Math.random().toString(36).slice(2)}`
  return { 'Idempotency-Key': key }
}

export async function openEnterpriseAccount(
  payload: EnterpriseOpenAccountPayload
): Promise<ApiResponse<EnterpriseAccount>> {
  const res = await api.post('/api/enterprise/cmp/accounts/open', payload, {
    headers: idempotencyHeaders(),
  })
  return res.data
}

export async function closeEnterpriseAccount(
  cmpAccountId: string
): Promise<ApiResponse<EnterpriseAccount>> {
  const res = await api.post(
    '/api/enterprise/cmp/accounts/close',
    { cmp_account_id: cmpAccountId },
    { headers: idempotencyHeaders() }
  )
  return res.data
}

export async function getEnterpriseAccount(
  cmpAccountId: string,
  options: { silent?: boolean } = {}
): Promise<ApiResponse<EnterpriseAccountDetail>> {
  const res = await api.get(
    `/api/enterprise/cmp/accounts/${cmpAccountId}`,
    options.silent
      ? ({
          skipBusinessError: true,
          skipErrorHandler: true,
        } as Record<string, unknown>)
      : undefined
  )
  return res.data
}

export async function updateEnterpriseAccountModels(
  cmpAccountId: string,
  models: string[]
): Promise<ApiResponse<EnterpriseAccountDetail>> {
  const res = await api.put(
    `/api/enterprise/cmp/accounts/${cmpAccountId}/models`,
    { models },
    { headers: idempotencyHeaders() }
  )
  return res.data
}

export async function getAdminUserModels(
  userId: number
): Promise<ApiResponse<string[]>> {
  const res = await api.get(`/api/user/${userId}/models`)
  return res.data
}

export async function listEnterpriseTariffs(
  cmpAccountId?: string,
  options: { silent?: boolean } = {}
): Promise<ApiResponse<EnterpriseTariff[]>> {
  const params = new URLSearchParams()
  if (cmpAccountId) params.set('cmp_account_id', cmpAccountId)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  const res = await api.get(
    `/api/enterprise/cmp/tariffs${suffix}`,
    options.silent
      ? ({
          skipBusinessError: true,
          skipErrorHandler: true,
        } as Record<string, unknown>)
      : undefined
  )
  return res.data
}

export async function createEnterpriseTariff(
  payload: EnterpriseTariffPayload
): Promise<ApiResponse<EnterpriseTariff>> {
  const res = await api.post('/api/enterprise/cmp/tariffs', payload, {
    headers: idempotencyHeaders(),
  })
  return res.data
}

export async function updateEnterpriseTariff(
  tariffId: number,
  payload: EnterpriseTariffPayload
): Promise<ApiResponse<EnterpriseTariff>> {
  const res = await api.put(
    `/api/enterprise/cmp/tariffs/${tariffId}`,
    payload,
    {
      headers: idempotencyHeaders(),
    }
  )
  return res.data
}

export async function disableEnterpriseTariff(
  tariffId: number
): Promise<ApiResponse<{ disabled: boolean }>> {
  const res = await api.post(
    `/api/enterprise/cmp/tariffs/${tariffId}/disable`,
    {},
    { headers: idempotencyHeaders() }
  )
  return res.data
}

export async function listEnterpriseBills(
  cmpAccountId?: string
): Promise<ApiResponse<EnterpriseBill[]>> {
  const params = new URLSearchParams()
  if (cmpAccountId) params.set('cmp_account_id', cmpAccountId)
  const suffix = params.toString() ? `?${params.toString()}` : ''
  const res = await api.get(`/api/enterprise/cmp/bills${suffix}`)
  return res.data
}

export async function getEnterpriseBill(
  billId: number
): Promise<ApiResponse<EnterpriseBillDetailResponse>> {
  const res = await api.get(`/api/enterprise/cmp/bills/${billId}`)
  return res.data
}

export async function ackEnterpriseBill(
  billId: number
): Promise<ApiResponse<EnterpriseBill>> {
  const res = await api.post(
    `/api/enterprise/cmp/bills/${billId}/ack`,
    {},
    { headers: idempotencyHeaders() }
  )
  return res.data
}

export async function generateEnterpriseBill(
  payload: EnterpriseBillPayload = {}
): Promise<ApiResponse<EnterpriseBill[]>> {
  const res = await api.post('/api/enterprise/cmp/bills/generate', payload, {
    headers: idempotencyHeaders(),
  })
  return res.data
}
