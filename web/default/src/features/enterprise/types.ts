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
export type EnterpriseAccountStatus = 'enabled' | 'disabled'
export type EnterpriseTariffKind = 'prepaid' | 'paygo'
export type EnterpriseTariffStatus =
  | 'pending'
  | 'active'
  | 'enabled'
  | 'disabled'
  | 'expired'
export type EnterpriseBillStatus = 'open' | 'acked' | 'voided'

export interface EnterpriseAccount {
  id: number
  user_id: number
  cmp_account_id: string
  virtual_id?: string
  enterprise_user_id?: string
  status: EnterpriseAccountStatus
  grace_period_days: number
  overage_limit_cents: number
  current_overage_cents: number
  config?: string
  created_at?: number
  updated_at?: number
}

export interface EnterpriseAccountDetail {
  account: EnterpriseAccount
  models: string[]
}

export interface EnterpriseOpenAccountPayload {
  user_id: number
  cmp_account_id: string
  virtual_id?: string
  enterprise_user_id?: string
  grace_period_days?: number
  overage_limit_cents?: number
}

export interface EnterpriseTariff {
  id: number
  enterprise_account_id: number
  model_name: string
  kind: EnterpriseTariffKind
  status: EnterpriseTariffStatus
  currency: string
  package_tokens: number
  used_tokens: number
  input_price_cents: number
  output_price_cents: number
  overage_price_cents: number
  started_at: number
  expires_at: number
  created_time: number
  created_at?: number
  updated_at?: number
}

export interface EnterpriseTariffPayload {
  cmp_account_id: string
  model_name: string
  kind: EnterpriseTariffKind
  status: EnterpriseTariffStatus
  currency?: string
  package_tokens?: number
  input_price_cents?: number
  output_price_cents?: number
  overage_price_cents?: number
  expires_at?: number
}

export interface EnterpriseBill {
  id: number
  enterprise_account_id: number
  period_start: number
  period_end: number
  status: EnterpriseBillStatus
  total_amount_cents: number
  total_tokens: number
  snapshot?: string
  acked_at: number
  created_at?: number
  updated_at?: number
}

export interface EnterpriseBillDetail {
  id: number
  enterprise_bill_id: number
  model_name: string
  tariff_id: number
  tariff_kind: string
  input_tokens: number
  output_tokens: number
  total_tokens: number
  amount_cents: number
  snapshot?: string
  created_at?: number
}

export interface EnterpriseBillPayload {
  cmp_account_id?: string
  account_id?: number
  period_start?: number
  period_end?: number
  void_and_regenerate?: boolean
}

export interface EnterpriseBillDetailResponse {
  bill: EnterpriseBill
  details: EnterpriseBillDetail[]
}

export interface ApiResponse<T = unknown> {
  success: boolean
  message?: string
  data?: T
}
