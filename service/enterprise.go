package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const BillingSourceEnterprise = "enterprise"

const (
	enterpriseMaintenanceTickInterval = time.Minute
	enterpriseBillGenerationInterval  = time.Hour
)

var (
	enterpriseMaintenanceOnce    sync.Once
	enterpriseMaintenanceRunning atomic.Bool
	enterpriseBillGenerationLast atomic.Int64
)

type EnterpriseFunding struct{}

func (e *EnterpriseFunding) Source() string { return BillingSourceEnterprise }
func (e *EnterpriseFunding) PreConsume(amount int) error {
	return nil
}
func (e *EnterpriseFunding) Settle(delta int) error {
	return nil
}
func (e *EnterpriseFunding) Refund() error {
	return nil
}

type EnterpriseAdmission struct {
	Account *model.EnterpriseAccount
	Models  []string
}

func EnterpriseAccountForUser(userId int) (*model.EnterpriseAccount, bool, error) {
	account, err := model.GetEnterpriseAccountByUserId(userId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return account, true, nil
}

func IsEnterpriseUser(userId int) bool {
	_, ok, err := EnterpriseAccountForUser(userId)
	return ok && err == nil
}

func EnsureEnterpriseModelAdmission(userId int, tokenId int, modelName string) (*EnterpriseAdmission, error) {
	account, ok, err := EnterpriseAccountForUser(userId)
	if err != nil || !ok {
		return nil, err
	}
	if account.Status != model.EnterpriseAccountStatusEnabled {
		return nil, fmt.Errorf("enterprise account %s is disabled", account.CMPAccountId)
	}
	matchName := ratio_setting.FormatMatchingModelName(modelName)
	granted, err := model.EnterpriseModelGranted(account.Id, matchName)
	if err != nil {
		return nil, err
	}
	if !granted {
		granted, err = model.EnterpriseModelGranted(account.Id, modelName)
		if err != nil {
			return nil, err
		}
	}
	if !granted {
		return nil, fmt.Errorf("enterprise model %s is not authorized", modelName)
	}
	hasTariff, err := model.HasEffectiveEnterpriseTariff(account.Id, matchName)
	if err != nil {
		return nil, err
	}
	if !hasTariff && matchName != modelName {
		hasTariff, err = model.HasEffectiveEnterpriseTariff(account.Id, modelName)
		if err != nil {
			return nil, err
		}
	}
	if !hasTariff {
		return nil, fmt.Errorf("enterprise model %s has no effective tariff", modelName)
	}
	return &EnterpriseAdmission{Account: account}, nil
}

func EnterpriseAvailableModels(userId int) ([]string, error) {
	account, ok, err := EnterpriseAccountForUser(userId)
	if err != nil || !ok {
		return nil, err
	}
	if account.Status != model.EnterpriseAccountStatusEnabled {
		return []string{}, nil
	}
	grantedModels, err := model.GetEnterpriseGrantedModels(account.Id)
	if err != nil {
		return nil, err
	}
	available := make([]string, 0, len(grantedModels))
	for _, modelName := range grantedModels {
		hasTariff, err := model.HasEffectiveEnterpriseTariff(account.Id, modelName)
		if err != nil {
			return nil, err
		}
		if hasTariff {
			available = append(available, modelName)
		}
	}
	return available, nil
}

func EnterpriseTokenModelsAllowed(userId int, modelLimitsEnabled bool, modelLimits string) error {
	if !modelLimitsEnabled || strings.TrimSpace(modelLimits) == "" {
		return nil
	}
	account, ok, err := EnterpriseAccountForUser(userId)
	if err != nil || !ok {
		return err
	}
	available, err := EnterpriseAvailableModels(account.UserId)
	if err != nil {
		return err
	}
	availableSet := make(map[string]bool, len(available))
	for _, m := range available {
		availableSet[m] = true
	}
	for _, limit := range strings.Split(modelLimits, ",") {
		limit = strings.TrimSpace(limit)
		if limit == "" {
			continue
		}
		if !availableSet[limit] {
			return fmt.Errorf("enterprise token model %s is not available", limit)
		}
	}
	return nil
}

type EnterpriseSettlementResult struct {
	Usage       *model.EnterpriseUsage       `json:"usage"`
	Splits      []model.EnterpriseUsageSplit `json:"splits"`
	AmountCents int64                        `json:"amount_cents"`
}

func SettleEnterpriseTextUsage(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.Usage, quota int) (*EnterpriseSettlementResult, error) {
	if relayInfo == nil || relayInfo.BillingSource != BillingSourceEnterprise {
		return nil, nil
	}
	if usage == nil {
		return nil, errors.New("enterprise usage settlement requires upstream usage")
	}
	account, err := model.GetEnabledEnterpriseAccountByUserId(relayInfo.UserId)
	if err != nil {
		return nil, err
	}
	inputTokens := usage.PromptTokens
	outputTokens := usage.CompletionTokens
	if usage.InputTokens > 0 || usage.OutputTokens > 0 {
		inputTokens = usage.InputTokens
		outputTokens = usage.OutputTokens
	}
	totalTokens := inputTokens + outputTokens
	if totalTokens <= 0 {
		totalTokens = usage.TotalTokens
	}
	if totalTokens <= 0 {
		return nil, errors.New("enterprise usage settlement requires positive token usage")
	}
	if inputTokens <= 0 && outputTokens <= 0 {
		inputTokens = totalTokens
	}

	modelName := ratio_setting.FormatMatchingModelName(relayInfo.OriginModelName)
	tariffs, err := model.GetEffectiveEnterpriseTariffs(account.Id, modelName)
	if err != nil {
		return nil, err
	}
	if len(tariffs) == 0 && modelName != relayInfo.OriginModelName {
		tariffs, err = model.GetEffectiveEnterpriseTariffs(account.Id, relayInfo.OriginModelName)
		if err != nil {
			return nil, err
		}
	}
	if len(tariffs) == 0 {
		return nil, fmt.Errorf("enterprise model %s has no effective tariff", relayInfo.OriginModelName)
	}

	var prepaid *model.EnterpriseTariff
	var paygo *model.EnterpriseTariff
	for i := range tariffs {
		switch tariffs[i].Kind {
		case model.EnterpriseTariffKindPrepaid:
			if prepaid == nil {
				prepaid = &tariffs[i]
			}
		case model.EnterpriseTariffKindPayGo:
			if paygo == nil {
				paygo = &tariffs[i]
			}
		}
	}

	now := common.GetTimestamp()
	result := &EnterpriseSettlementResult{}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		remaining := int64(totalTokens)
		inputRemaining := int64(inputTokens)
		outputRemaining := int64(outputTokens)
		splits := make([]model.EnterpriseUsageSplit, 0, 2)

		if prepaid != nil {
			if prepaid.Status == model.EnterpriseTariffStatusPending && prepaid.StartedAt == 0 {
				prepaid.Status = model.EnterpriseTariffStatusActive
				prepaid.StartedAt = now
				key := model.BuildEnterpriseTariffEffectiveKey(prepaid.EnterpriseAccountId, prepaid.ModelName, prepaid.Kind)
				prepaid.EffectiveKey = &key
			}
			included := prepaid.PackageTokens - prepaid.UsedTokens
			if included < 0 {
				included = 0
			}
			useIncluded := minInt64(remaining, included)
			if useIncluded > 0 {
				prepaid.UsedTokens += useIncluded
				remaining -= useIncluded
				inputUsed, outputUsed := splitTokenRemainder(inputRemaining, outputRemaining, useIncluded)
				inputRemaining -= inputUsed
				outputRemaining -= outputUsed
				splits = append(splits, model.EnterpriseUsageSplit{
					EnterpriseAccountId: account.Id,
					TariffId:            prepaid.Id,
					TariffKind:          prepaid.Kind,
					ModelName:           relayInfo.OriginModelName,
					Tokens:              useIncluded,
					AmountCents:         0,
				})
			}
			if err := tx.Model(&model.EnterpriseTariff{}).Where("id = ?", prepaid.Id).Updates(map[string]any{
				"status":        prepaid.Status,
				"started_at":    prepaid.StartedAt,
				"used_tokens":   prepaid.UsedTokens,
				"effective_key": prepaid.EffectiveKey,
			}).Error; err != nil {
				return err
			}
		}

		var amountCents int64
		if remaining > 0 {
			if paygo != nil {
				inputPrice := centsForTokens(inputRemaining, paygo.InputPriceCents)
				outputPrice := centsForTokens(outputRemaining, paygo.OutputPriceCents)
				amountCents = inputPrice + outputPrice
				splits = append(splits, model.EnterpriseUsageSplit{
					EnterpriseAccountId: account.Id,
					TariffId:            paygo.Id,
					TariffKind:          paygo.Kind,
					ModelName:           relayInfo.OriginModelName,
					Tokens:              remaining,
					AmountCents:         amountCents,
				})
			} else if prepaid != nil && prepaid.OveragePriceCents > 0 {
				amountCents = centsForTokens(remaining, prepaid.OveragePriceCents)
				splits = append(splits, model.EnterpriseUsageSplit{
					EnterpriseAccountId: account.Id,
					TariffId:            prepaid.Id,
					TariffKind:          "prepaid_overage",
					ModelName:           relayInfo.OriginModelName,
					Tokens:              remaining,
					AmountCents:         amountCents,
				})
			} else {
				return fmt.Errorf("enterprise model %s has no pay-as-you-go or overage price", relayInfo.OriginModelName)
			}
		}

		if account.OverageLimitCents > 0 && amountCents > 0 && account.CurrentOverageCents+amountCents > account.OverageLimitCents {
			return fmt.Errorf("enterprise account %s overage limit exceeded", account.CMPAccountId)
		}

		usageSnapshotBytes, err := common.Marshal(usage)
		if err != nil {
			return err
		}
		usageRow := model.EnterpriseUsage{
			RequestId:           relayInfo.RequestId,
			EnterpriseAccountId: account.Id,
			UserId:              relayInfo.UserId,
			TokenId:             relayInfo.TokenId,
			ChannelId:           relayInfo.ChannelId,
			ModelName:           relayInfo.OriginModelName,
			InputTokens:         inputTokens,
			OutputTokens:        outputTokens,
			TotalTokens:         totalTokens,
			AmountCents:         amountCents,
			Quota:               quota,
			UsageSnapshot:       string(usageSnapshotBytes),
		}
		if err := tx.Create(&usageRow).Error; err != nil {
			return err
		}
		for i := range splits {
			splits[i].EnterpriseUsageId = usageRow.Id
			if err := tx.Create(&splits[i]).Error; err != nil {
				return err
			}
		}
		if amountCents > 0 {
			if err := tx.Model(&model.EnterpriseAccount{}).Where("id = ?", account.Id).
				Update("current_overage_cents", gorm.Expr("current_overage_cents + ?", amountCents)).Error; err != nil {
				return err
			}
		}
		result.Usage = &usageRow
		result.Splits = splits
		result.AmountCents = amountCents
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func SettleEnterpriseTaskUsage(ctx context.Context, task *model.Task, totalTokens int) (*EnterpriseSettlementResult, error) {
	if task == nil || task.PrivateData.BillingSource != BillingSourceEnterprise {
		return nil, nil
	}
	if totalTokens <= 0 {
		return nil, errors.New("enterprise task usage settlement requires positive token usage")
	}
	modelName := taskModelName(task)
	if modelName == "" {
		return nil, errors.New("enterprise task usage settlement requires model name")
	}
	relayInfo := &relaycommon.RelayInfo{
		RequestId:       task.TaskID,
		UserId:          task.UserId,
		TokenId:         task.PrivateData.TokenId,
		OriginModelName: modelName,
		BillingSource:   BillingSourceEnterprise,
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelId: task.ChannelId},
	}
	usage := &dto.Usage{
		PromptTokens: totalTokens,
		TotalTokens:  totalTokens,
	}
	return SettleEnterpriseTextUsage(nil, relayInfo, usage, task.Quota)
}

func EnterpriseOtherInfo() map[string]interface{} {
	return map[string]interface{}{"billing_source": BillingSourceEnterprise}
}

func AddEnterpriseBillingOtherInfo(other map[string]interface{}, result *EnterpriseSettlementResult) map[string]interface{} {
	if other == nil {
		other = map[string]interface{}{}
	}
	other["billing_source"] = BillingSourceEnterprise
	if result != nil && result.Usage != nil {
		other["enterprise_usage_id"] = result.Usage.Id
		other["enterprise_amount_cents"] = result.AmountCents
	}
	return other
}

func AddEnterpriseSettlementError(other map[string]interface{}, err error) map[string]interface{} {
	if other == nil {
		other = map[string]interface{}{}
	}
	if err != nil {
		other["billing_source"] = BillingSourceEnterprise
		other["enterprise_settlement_error"] = err.Error()
	}
	return other
}

func StartEnterpriseMaintenanceTask() {
	enterpriseMaintenanceOnce.Do(func() {
		if !common.IsMasterNode {
			return
		}
		gopool.Go(func() {
			ctx := context.Background()
			logger.LogInfo(ctx, fmt.Sprintf("enterprise maintenance task started: tick=%s", enterpriseMaintenanceTickInterval))
			ticker := time.NewTicker(enterpriseMaintenanceTickInterval)
			defer ticker.Stop()

			runEnterpriseMaintenanceOnce()
			for range ticker.C {
				runEnterpriseMaintenanceOnce()
			}
		})
	})
}

func runEnterpriseMaintenanceOnce() {
	if !enterpriseMaintenanceRunning.CompareAndSwap(false, true) {
		return
	}
	defer enterpriseMaintenanceRunning.Store(false)

	ctx := context.Background()
	if n, err := StartExpiredEnterprisePrepaidTariffs(); err != nil {
		logger.LogWarn(ctx, fmt.Sprintf("enterprise prepaid start task failed: %v", err))
	} else if common.DebugEnabled && n > 0 {
		logger.LogDebug(ctx, "enterprise prepaid start task: started_count=%d", n)
	}

	lastRun := time.Unix(enterpriseBillGenerationLast.Load(), 0)
	if time.Since(lastRun) < enterpriseBillGenerationInterval {
		return
	}
	bills, err := GenerateDueEnterpriseBills(time.Now())
	if err != nil {
		logger.LogWarn(ctx, fmt.Sprintf("enterprise bill generation task failed: %v", err))
		return
	}
	enterpriseBillGenerationLast.Store(time.Now().Unix())
	if common.DebugEnabled && len(bills) > 0 {
		logger.LogDebug(ctx, "enterprise bill generation task: generated_count=%d", len(bills))
	}
}

func StartExpiredEnterprisePrepaidTariffs() (int64, error) {
	now := common.GetTimestamp()
	var tariffs []model.EnterpriseTariff
	if err := model.DB.Where("kind = ? AND status = ? AND started_at = 0", model.EnterpriseTariffKindPrepaid, model.EnterpriseTariffStatusPending).
		Find(&tariffs).Error; err != nil {
		return 0, err
	}
	var changed int64
	for _, tariff := range tariffs {
		var account model.EnterpriseAccount
		if err := model.DB.First(&account, "id = ?", tariff.EnterpriseAccountId).Error; err != nil {
			return changed, err
		}
		graceDays := account.GracePeriodDays
		if graceDays <= 0 {
			graceDays = 3
		}
		if tariff.CreatedTime > 0 && tariff.CreatedTime+int64(graceDays*86400) > now {
			continue
		}
		key := model.BuildEnterpriseTariffEffectiveKey(tariff.EnterpriseAccountId, tariff.ModelName, tariff.Kind)
		if err := model.DB.Model(&model.EnterpriseTariff{}).Where("id = ?", tariff.Id).Updates(map[string]any{
			"status":        model.EnterpriseTariffStatusActive,
			"started_at":    now,
			"effective_key": &key,
		}).Error; err != nil {
			return changed, err
		}
		changed++
	}
	return changed, nil
}

func EnterpriseBillingPeriod(t time.Time) (int64, int64) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	bt := t.In(loc)
	startMonth := time.Date(bt.Year(), bt.Month(), 27, 0, 0, 0, 0, loc)
	if bt.Before(startMonth) {
		startMonth = startMonth.AddDate(0, -1, 0)
	}
	endMonth := startMonth.AddDate(0, 1, 0)
	return startMonth.Unix(), endMonth.Unix()
}

func PreviousEnterpriseBillingPeriod(t time.Time) (int64, int64) {
	currentStart, _ := EnterpriseBillingPeriod(t)
	return EnterpriseBillingPeriod(time.Unix(currentStart, 0).Add(-time.Second))
}

func GenerateDueEnterpriseBills(now time.Time) ([]model.EnterpriseBill, error) {
	periodStart, periodEnd := PreviousEnterpriseBillingPeriod(now)
	return GenerateEnterpriseBills(0, periodStart, periodEnd, false)
}

func GenerateEnterpriseBills(accountId int, periodStart, periodEnd int64, voidAndRegenerate bool) ([]model.EnterpriseBill, error) {
	if periodStart <= 0 || periodEnd <= periodStart {
		return nil, errors.New("invalid enterprise billing period")
	}
	var accounts []model.EnterpriseAccount
	query := model.DB.Model(&model.EnterpriseAccount{})
	if accountId > 0 {
		query = query.Where("id = ?", accountId)
	}
	if err := query.Find(&accounts).Error; err != nil {
		return nil, err
	}
	if accountId > 0 && len(accounts) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	bills := make([]model.EnterpriseBill, 0, len(accounts))
	for _, account := range accounts {
		bill, err := GenerateEnterpriseBill(account.Id, periodStart, periodEnd, voidAndRegenerate)
		if err != nil {
			return bills, err
		}
		bills = append(bills, *bill)
	}
	return bills, nil
}

func GenerateEnterpriseBill(accountId int, periodStart, periodEnd int64, voidAndRegenerate bool) (*model.EnterpriseBill, error) {
	if voidAndRegenerate {
		if err := VoidUnackedEnterpriseBill(accountId, periodStart, periodEnd); err != nil {
			return nil, err
		}
	}
	return EnsureEnterpriseBill(accountId, periodStart, periodEnd)
}

func VoidUnackedEnterpriseBill(accountId int, periodStart, periodEnd int64) error {
	var existing model.EnterpriseBill
	err := model.DB.Where("enterprise_account_id = ? AND period_start = ? AND period_end = ? AND status <> ?",
		accountId, periodStart, periodEnd, model.EnterpriseBillStatusVoided).First(&existing).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if existing.Status == model.EnterpriseBillStatusAcked {
		return errors.New("acked enterprise bill cannot be voided")
	}
	return model.DB.Model(&existing).Updates(map[string]any{
		"status": model.EnterpriseBillStatusVoided,
	}).Error
}

func EnsureEnterpriseBill(accountId int, periodStart, periodEnd int64) (*model.EnterpriseBill, error) {
	var existing model.EnterpriseBill
	if err := model.DB.Where("enterprise_account_id = ? AND period_start = ? AND period_end = ? AND status <> ?",
		accountId, periodStart, periodEnd, model.EnterpriseBillStatusVoided).First(&existing).Error; err == nil {
		return &existing, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	type aggRow struct {
		ModelName   string
		TariffId    int
		TariffKind  string
		TotalTokens int64
		AmountCents int64
	}
	var rows []aggRow
	if err := model.DB.Model(&model.EnterpriseUsageSplit{}).
		Select("model_name, tariff_id, tariff_kind, SUM(tokens) AS total_tokens, SUM(amount_cents) AS amount_cents").
		Where("enterprise_account_id = ? AND created_at >= ? AND created_at < ?", accountId, periodStart, periodEnd).
		Group("model_name, tariff_id, tariff_kind").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	bill := &model.EnterpriseBill{
		EnterpriseAccountId: accountId,
		PeriodStart:         periodStart,
		PeriodEnd:           periodEnd,
		Status:              model.EnterpriseBillStatusOpen,
	}
	return bill, model.DB.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			bill.TotalTokens += row.TotalTokens
			bill.TotalAmountCents += row.AmountCents
		}
		if err := tx.Create(bill).Error; err != nil {
			return err
		}
		for _, row := range rows {
			detail := model.EnterpriseBillDetail{
				EnterpriseBillId: bill.Id,
				ModelName:        row.ModelName,
				TariffId:         row.TariffId,
				TariffKind:       row.TariffKind,
				TotalTokens:      row.TotalTokens,
				AmountCents:      row.AmountCents,
			}
			if err := tx.Create(&detail).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func EnterpriseIdempotencyHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func EnterpriseIdempotencyReplay(route, key, requestHash string) (*model.EnterpriseIdempotencyRecord, bool, error) {
	if key == "" {
		return nil, false, nil
	}
	var record model.EnterpriseIdempotencyRecord
	err := model.DB.Where("route = ? AND key = ?", route, key).First(&record).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if record.RequestHash != requestHash {
		return nil, true, fmt.Errorf("idempotency key reused with different request body")
	}
	return &record, true, nil
}

func SaveEnterpriseIdempotency(route, key, requestHash string, statusCode int, response any) error {
	if key == "" {
		return nil
	}
	body, err := common.Marshal(response)
	if err != nil {
		return err
	}
	record := model.EnterpriseIdempotencyRecord{
		Route:       route,
		Key:         key,
		RequestHash: requestHash,
		StatusCode:  statusCode,
		Response:    string(body),
	}
	return model.DB.Where("route = ? AND key = ?", route, key).FirstOrCreate(&record).Error
}

func EnterpriseAPIError(err error) *types.NewAPIError {
	return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusForbidden, types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func splitTokenRemainder(inputTokens, outputTokens, take int64) (int64, int64) {
	total := inputTokens + outputTokens
	if total <= 0 || take <= 0 {
		return 0, 0
	}
	if take >= total {
		return inputTokens, outputTokens
	}
	input := inputTokens * take / total
	output := take - input
	if output > outputTokens {
		output = outputTokens
		input = take - output
	}
	if input > inputTokens {
		input = inputTokens
		output = take - input
	}
	return input, output
}

func centsForTokens(tokens int64, centsPerMillion int64) int64 {
	if tokens <= 0 || centsPerMillion <= 0 {
		return 0
	}
	return (tokens*centsPerMillion + 999999) / 1000000
}

// SettleEnterpriseOrWalletQuota handles settlement for either enterprise or wallet billing
func SettleEnterpriseOrWalletQuota(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, quota int, settleFunc func() (*EnterpriseSettlementResult, error)) (settleQuota int, settlement *EnterpriseSettlementResult, err error) {
	if relayInfo.BillingSource != BillingSourceEnterprise {
		return quota, nil, nil
	}
	settlement, err = settleFunc()
	if err != nil {
		logger.LogError(ctx, "error settling enterprise billing: "+err.Error())
	}
	return 0, settlement, err
}

// UpdateQuotaForBillingSource updates user and channel quota based on billing source
func UpdateQuotaForBillingSource(relayInfo *relaycommon.RelayInfo, quota int) {
	effectiveQuota := quota
	if relayInfo.BillingSource == BillingSourceEnterprise {
		effectiveQuota = 0
	}
	model.UpdateUserUsedQuotaAndRequestCount(relayInfo.UserId, effectiveQuota)
	model.UpdateChannelUsedQuota(relayInfo.ChannelId, effectiveQuota)
}

// FinalizeEnterpriseLogInfo adds enterprise billing info to log metadata
func FinalizeEnterpriseLogInfo(billingSource string, other map[string]interface{}, settlement *EnterpriseSettlementResult, err error) map[string]interface{} {
	if billingSource != BillingSourceEnterprise {
		return other
	}
	other = AddEnterpriseBillingOtherInfo(other, settlement)
	other = AddEnterpriseSettlementError(other, err)
	return other
}
