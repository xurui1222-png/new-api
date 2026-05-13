package model

import (
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	EnterpriseAccountStatusEnabled  = "enabled"
	EnterpriseAccountStatusDisabled = "disabled"

	EnterpriseTariffKindPrepaid = "prepaid"
	EnterpriseTariffKindPayGo   = "paygo"

	EnterpriseTariffStatusPending  = "pending"
	EnterpriseTariffStatusActive   = "active"
	EnterpriseTariffStatusEnabled  = "enabled"
	EnterpriseTariffStatusDisabled = "disabled"
	EnterpriseTariffStatusExpired  = "expired"

	EnterpriseBillStatusOpen   = "open"
	EnterpriseBillStatusAcked  = "acked"
	EnterpriseBillStatusVoided = "voided"
)

type EnterpriseAccount struct {
	Id                  int    `json:"id"`
	UserId              int    `json:"user_id" gorm:"uniqueIndex;not null"`
	CMPAccountId        string `json:"cmp_account_id" gorm:"type:varchar(128);uniqueIndex;not null"`
	VirtualId           string `json:"virtual_id" gorm:"type:varchar(128);index"`
	EnterpriseUserId    string `json:"enterprise_user_id" gorm:"type:varchar(128);index"`
	Status              string `json:"status" gorm:"type:varchar(32);index;not null;default:'enabled'"`
	GracePeriodDays     int    `json:"grace_period_days" gorm:"not null;default:3"`
	OverageLimitCents   int64  `json:"overage_limit_cents" gorm:"type:bigint;not null;default:0"`
	CurrentOverageCents int64  `json:"current_overage_cents" gorm:"type:bigint;not null;default:0"`
	Config              string `json:"config" gorm:"type:text"`
	CreatedAt           int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt           int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

type EnterpriseModelGrant struct {
	Id                  int    `json:"id"`
	EnterpriseAccountId int    `json:"enterprise_account_id" gorm:"index;not null;uniqueIndex:idx_enterprise_model_grant"`
	ModelName           string `json:"model_name" gorm:"type:varchar(191);not null;uniqueIndex:idx_enterprise_model_grant"`
	Enabled             bool   `json:"enabled" gorm:"not null;default:true;index"`
	CreatedAt           int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt           int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

type EnterpriseTariff struct {
	Id                  int     `json:"id"`
	EnterpriseAccountId int     `json:"enterprise_account_id" gorm:"index;not null"`
	ModelName           string  `json:"model_name" gorm:"type:varchar(191);index;not null"`
	Kind                string  `json:"kind" gorm:"type:varchar(32);index;not null"`
	Status              string  `json:"status" gorm:"type:varchar(32);index;not null"`
	EffectiveKey        *string `json:"effective_key" gorm:"type:varchar(191);uniqueIndex:idx_enterprise_tariff_effective_key"`
	Currency            string  `json:"currency" gorm:"type:varchar(16);not null;default:'CNY'"`
	PackageTokens       int64   `json:"package_tokens" gorm:"type:bigint;not null;default:0"`
	UsedTokens          int64   `json:"used_tokens" gorm:"type:bigint;not null;default:0"`
	InputPriceCents     int64   `json:"input_price_cents" gorm:"type:bigint;not null;default:0"`
	OutputPriceCents    int64   `json:"output_price_cents" gorm:"type:bigint;not null;default:0"`
	OveragePriceCents   int64   `json:"overage_price_cents" gorm:"type:bigint;not null;default:0"`
	StartedAt           int64   `json:"started_at" gorm:"type:bigint;not null;default:0"`
	ExpiresAt           int64   `json:"expires_at" gorm:"type:bigint;not null;default:0"`
	CreatedTime         int64   `json:"created_time" gorm:"type:bigint;index;not null;default:0"`
	Snapshot            string  `json:"snapshot" gorm:"type:text"`
	CreatedAt           int64   `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt           int64   `json:"updated_at" gorm:"autoUpdateTime"`
}

type EnterpriseUsage struct {
	Id                  int    `json:"id"`
	RequestId           string `json:"request_id" gorm:"type:varchar(64);index;not null"`
	EnterpriseAccountId int    `json:"enterprise_account_id" gorm:"index;not null"`
	UserId              int    `json:"user_id" gorm:"index;not null"`
	TokenId             int    `json:"token_id" gorm:"index;not null;default:0"`
	ChannelId           int    `json:"channel_id" gorm:"index;not null;default:0"`
	ModelName           string `json:"model_name" gorm:"type:varchar(191);index;not null"`
	InputTokens         int    `json:"input_tokens" gorm:"not null;default:0"`
	OutputTokens        int    `json:"output_tokens" gorm:"not null;default:0"`
	TotalTokens         int    `json:"total_tokens" gorm:"not null;default:0"`
	AmountCents         int64  `json:"amount_cents" gorm:"type:bigint;not null;default:0"`
	Quota               int    `json:"quota" gorm:"not null;default:0"`
	UsageSnapshot       string `json:"usage_snapshot" gorm:"type:text"`
	CreatedAt           int64  `json:"created_at" gorm:"autoCreateTime;index"`
}

type EnterpriseUsageSplit struct {
	Id                  int    `json:"id"`
	EnterpriseUsageId   int    `json:"enterprise_usage_id" gorm:"index;not null"`
	EnterpriseAccountId int    `json:"enterprise_account_id" gorm:"index;not null"`
	TariffId            int    `json:"tariff_id" gorm:"index;not null;default:0"`
	TariffKind          string `json:"tariff_kind" gorm:"type:varchar(32);index;not null"`
	ModelName           string `json:"model_name" gorm:"type:varchar(191);index;not null"`
	Tokens              int64  `json:"tokens" gorm:"type:bigint;not null;default:0"`
	AmountCents         int64  `json:"amount_cents" gorm:"type:bigint;not null;default:0"`
	Snapshot            string `json:"snapshot" gorm:"type:text"`
	CreatedAt           int64  `json:"created_at" gorm:"autoCreateTime;index"`
}

type EnterpriseBill struct {
	Id                  int    `json:"id"`
	EnterpriseAccountId int    `json:"enterprise_account_id" gorm:"index;not null"`
	PeriodStart         int64  `json:"period_start" gorm:"type:bigint;index;not null"`
	PeriodEnd           int64  `json:"period_end" gorm:"type:bigint;index;not null"`
	Status              string `json:"status" gorm:"type:varchar(32);index;not null;default:'open'"`
	TotalAmountCents    int64  `json:"total_amount_cents" gorm:"type:bigint;not null;default:0"`
	TotalTokens         int64  `json:"total_tokens" gorm:"type:bigint;not null;default:0"`
	Snapshot            string `json:"snapshot" gorm:"type:text"`
	AckedAt             int64  `json:"acked_at" gorm:"type:bigint;not null;default:0"`
	CreatedAt           int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt           int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

type EnterpriseBillDetail struct {
	Id               int    `json:"id"`
	EnterpriseBillId int    `json:"enterprise_bill_id" gorm:"index;not null"`
	ModelName        string `json:"model_name" gorm:"type:varchar(191);index;not null"`
	TariffId         int    `json:"tariff_id" gorm:"index;not null;default:0"`
	TariffKind       string `json:"tariff_kind" gorm:"type:varchar(32);index;not null"`
	InputTokens      int64  `json:"input_tokens" gorm:"type:bigint;not null;default:0"`
	OutputTokens     int64  `json:"output_tokens" gorm:"type:bigint;not null;default:0"`
	TotalTokens      int64  `json:"total_tokens" gorm:"type:bigint;not null;default:0"`
	AmountCents      int64  `json:"amount_cents" gorm:"type:bigint;not null;default:0"`
	Snapshot         string `json:"snapshot" gorm:"type:text"`
	CreatedAt        int64  `json:"created_at" gorm:"autoCreateTime"`
}

type EnterpriseIdempotencyRecord struct {
	Id          int    `json:"id"`
	Route       string `json:"route" gorm:"type:varchar(191);not null;uniqueIndex:idx_enterprise_idempotency"`
	Key         string `json:"key" gorm:"type:varchar(191);not null;uniqueIndex:idx_enterprise_idempotency"`
	RequestHash string `json:"request_hash" gorm:"type:varchar(128);not null"`
	StatusCode  int    `json:"status_code" gorm:"not null;default:200"`
	Response    string `json:"response" gorm:"type:text"`
	CreatedAt   int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

func BuildEnterpriseTariffEffectiveKey(accountId int, modelName, kind string) string {
	return fmt.Sprintf("%d:%s:%s", accountId, modelName, kind)
}

func IsEnterpriseTariffEffective(kind, status string) bool {
	switch kind {
	case EnterpriseTariffKindPrepaid:
		return status == EnterpriseTariffStatusPending || status == EnterpriseTariffStatusActive
	case EnterpriseTariffKindPayGo:
		return status == EnterpriseTariffStatusEnabled
	default:
		return false
	}
}

func GetEnterpriseAccountByUserId(userId int) (*EnterpriseAccount, error) {
	var account EnterpriseAccount
	err := DB.Where("user_id = ?", userId).First(&account).Error
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func GetEnabledEnterpriseAccountByUserId(userId int) (*EnterpriseAccount, error) {
	account, err := GetEnterpriseAccountByUserId(userId)
	if err != nil {
		return nil, err
	}
	if account.Status != EnterpriseAccountStatusEnabled {
		return nil, errors.New("enterprise account disabled")
	}
	return account, nil
}

func GetEnterpriseAccountByCMP(cmpAccountId string) (*EnterpriseAccount, error) {
	var account EnterpriseAccount
	err := DB.Where("cmp_account_id = ?", cmpAccountId).First(&account).Error
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func EnterpriseAccountExists(userId int) bool {
	var count int64
	if err := DB.Model(&EnterpriseAccount{}).Where("user_id = ?", userId).Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

func UpsertEnterpriseModelGrants(accountId int, modelNames []string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&EnterpriseModelGrant{}).
			Where("enterprise_account_id = ?", accountId).
			Update("enabled", false).Error; err != nil {
			return err
		}
		for _, modelName := range modelNames {
			grant := EnterpriseModelGrant{
				EnterpriseAccountId: accountId,
				ModelName:           modelName,
				Enabled:             true,
			}
			if err := tx.Where("enterprise_account_id = ? AND model_name = ?", accountId, modelName).
				Assign(map[string]any{"enabled": true}).
				FirstOrCreate(&grant).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func GetEnterpriseGrantedModels(accountId int) ([]string, error) {
	var grants []EnterpriseModelGrant
	if err := DB.Where("enterprise_account_id = ? AND enabled = ?", accountId, true).
		Find(&grants).Error; err != nil {
		return nil, err
	}
	models := make([]string, 0, len(grants))
	for _, grant := range grants {
		models = append(models, grant.ModelName)
	}
	return models, nil
}

func EnterpriseModelGranted(accountId int, modelName string) (bool, error) {
	var count int64
	err := DB.Model(&EnterpriseModelGrant{}).
		Where("enterprise_account_id = ? AND model_name = ? AND enabled = ?", accountId, modelName, true).
		Count(&count).Error
	return count > 0, err
}

func GetEffectiveEnterpriseTariffs(accountId int, modelName string) ([]EnterpriseTariff, error) {
	now := common.GetTimestamp()
	var tariffs []EnterpriseTariff
	err := DB.Where("enterprise_account_id = ? AND model_name = ? AND effective_key IS NOT NULL", accountId, modelName).
		Where("expires_at = 0 OR expires_at > ?", now).
		Order("kind asc, id asc").
		Find(&tariffs).Error
	return tariffs, err
}

func HasEffectiveEnterpriseTariff(accountId int, modelName string) (bool, error) {
	var count int64
	now := common.GetTimestamp()
	err := DB.Model(&EnterpriseTariff{}).
		Where("enterprise_account_id = ? AND model_name = ? AND effective_key IS NOT NULL", accountId, modelName).
		Where("expires_at = 0 OR expires_at > ?", now).
		Count(&count).Error
	return count > 0, err
}
