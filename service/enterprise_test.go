package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupEnterpriseTestDB(t *testing.T) {
	t.Helper()
	oldDB := model.DB
	oldLogDB := model.LOG_DB
	t.Cleanup(func() {
		model.DB = oldDB
		model.LOG_DB = oldLogDB
	})
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	model.DB = db
	model.LOG_DB = db
	if err := db.AutoMigrate(
		&model.User{},
		&model.Token{},
		&model.Channel{},
		&model.Task{},
		&model.Log{},
		&model.EnterpriseAccount{},
		&model.EnterpriseModelGrant{},
		&model.EnterpriseTariff{},
		&model.EnterpriseUsage{},
		&model.EnterpriseUsageSplit{},
		&model.EnterpriseBill{},
		&model.EnterpriseBillDetail{},
		&model.EnterpriseIdempotencyRecord{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

type enterpriseTestTaskAdaptor struct{}

func (enterpriseTestTaskAdaptor) Init(info *relaycommon.RelayInfo) {}
func (enterpriseTestTaskAdaptor) FetchTask(baseURL string, key string, body map[string]any, proxy string) (*http.Response, error) {
	return nil, nil
}
func (enterpriseTestTaskAdaptor) ParseTaskResult(body []byte) (*relaycommon.TaskInfo, error) {
	return nil, nil
}
func (enterpriseTestTaskAdaptor) AdjustBillingOnComplete(task *model.Task, taskResult *relaycommon.TaskInfo) int {
	return 0
}

func createEnterpriseFixture(t *testing.T) model.EnterpriseAccount {
	t.Helper()
	user := model.User{
		Username: "enterprise-user",
		Password: "password",
		Status:   common.UserStatusEnabled,
		Quota:    0,
		Group:    "default",
	}
	if err := model.DB.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	account := model.EnterpriseAccount{
		UserId:            user.Id,
		CMPAccountId:      "cmp_001",
		Status:            model.EnterpriseAccountStatusEnabled,
		GracePeriodDays:   3,
		OverageLimitCents: 1000000,
	}
	if err := model.DB.Create(&account).Error; err != nil {
		t.Fatalf("create account: %v", err)
	}
	if err := model.UpsertEnterpriseModelGrants(account.Id, []string{"gpt-test"}); err != nil {
		t.Fatalf("grant model: %v", err)
	}
	return account
}

func TestEnsureEnterpriseModelAdmissionRequiresTariff(t *testing.T) {
	setupEnterpriseTestDB(t)
	account := createEnterpriseFixture(t)

	if _, err := EnsureEnterpriseModelAdmission(account.UserId, 0, "gpt-test"); err == nil {
		t.Fatal("expected admission to fail without effective tariff")
	}

	key := model.BuildEnterpriseTariffEffectiveKey(account.Id, "gpt-test", model.EnterpriseTariffKindPayGo)
	tariff := model.EnterpriseTariff{
		EnterpriseAccountId: account.Id,
		ModelName:           "gpt-test",
		Kind:                model.EnterpriseTariffKindPayGo,
		Status:              model.EnterpriseTariffStatusEnabled,
		EffectiveKey:        &key,
		InputPriceCents:     1000000,
		OutputPriceCents:    2000000,
	}
	if err := model.DB.Create(&tariff).Error; err != nil {
		t.Fatalf("create tariff: %v", err)
	}

	if _, err := EnsureEnterpriseModelAdmission(account.UserId, 0, "gpt-test"); err != nil {
		t.Fatalf("expected admission success: %v", err)
	}
}

func TestSettleEnterpriseTextUsageUsesPrepaidThenPayGo(t *testing.T) {
	setupEnterpriseTestDB(t)
	account := createEnterpriseFixture(t)

	prepaidKey := model.BuildEnterpriseTariffEffectiveKey(account.Id, "gpt-test", model.EnterpriseTariffKindPrepaid)
	prepaid := model.EnterpriseTariff{
		EnterpriseAccountId: account.Id,
		ModelName:           "gpt-test",
		Kind:                model.EnterpriseTariffKindPrepaid,
		Status:              model.EnterpriseTariffStatusPending,
		EffectiveKey:        &prepaidKey,
		PackageTokens:       100,
		CreatedTime:         common.GetTimestamp(),
	}
	if err := model.DB.Create(&prepaid).Error; err != nil {
		t.Fatalf("create prepaid: %v", err)
	}
	paygoKey := model.BuildEnterpriseTariffEffectiveKey(account.Id, "gpt-test", model.EnterpriseTariffKindPayGo)
	paygo := model.EnterpriseTariff{
		EnterpriseAccountId: account.Id,
		ModelName:           "gpt-test",
		Kind:                model.EnterpriseTariffKindPayGo,
		Status:              model.EnterpriseTariffStatusEnabled,
		EffectiveKey:        &paygoKey,
		InputPriceCents:     1000000,
		OutputPriceCents:    2000000,
	}
	if err := model.DB.Create(&paygo).Error; err != nil {
		t.Fatalf("create paygo: %v", err)
	}

	ctx, _ := gin.CreateTestContext(nil)
	info := &relaycommon.RelayInfo{
		RequestId:       "req_001",
		UserId:          account.UserId,
		TokenId:         10,
		OriginModelName: "gpt-test",
		BillingSource:   BillingSourceEnterprise,
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelId: 20},
	}
	result, err := SettleEnterpriseTextUsage(ctx, info, &dto.Usage{
		PromptTokens:     100,
		CompletionTokens: 50,
		TotalTokens:      150,
	}, 999)
	if err != nil {
		t.Fatalf("settle enterprise usage: %v", err)
	}
	if result.AmountCents != 66 {
		t.Fatalf("amount cents = %d, want 66", result.AmountCents)
	}
	if len(result.Splits) != 2 {
		t.Fatalf("splits = %d, want 2", len(result.Splits))
	}

	var refreshedPrepaid model.EnterpriseTariff
	if err := model.DB.First(&refreshedPrepaid, "id = ?", prepaid.Id).Error; err != nil {
		t.Fatalf("load prepaid: %v", err)
	}
	if refreshedPrepaid.Status != model.EnterpriseTariffStatusActive || refreshedPrepaid.StartedAt == 0 {
		t.Fatalf("prepaid did not start on first successful settlement: %#v", refreshedPrepaid)
	}
	if refreshedPrepaid.UsedTokens != 100 {
		t.Fatalf("prepaid used tokens = %d, want 100", refreshedPrepaid.UsedTokens)
	}
}

func TestStartExpiredEnterprisePrepaidTariffsHonorsGracePeriod(t *testing.T) {
	setupEnterpriseTestDB(t)
	account := createEnterpriseFixture(t)
	now := common.GetTimestamp()

	oldKey := model.BuildEnterpriseTariffEffectiveKey(account.Id, "gpt-test", model.EnterpriseTariffKindPrepaid)
	oldTariff := model.EnterpriseTariff{
		EnterpriseAccountId: account.Id,
		ModelName:           "gpt-test",
		Kind:                model.EnterpriseTariffKindPrepaid,
		Status:              model.EnterpriseTariffStatusPending,
		EffectiveKey:        &oldKey,
		PackageTokens:       1000,
		CreatedTime:         now - 4*86400,
	}
	if err := model.DB.Create(&oldTariff).Error; err != nil {
		t.Fatalf("create old tariff: %v", err)
	}
	recentKey := model.BuildEnterpriseTariffEffectiveKey(account.Id, "gpt-recent", model.EnterpriseTariffKindPrepaid)
	recentTariff := model.EnterpriseTariff{
		EnterpriseAccountId: account.Id,
		ModelName:           "gpt-recent",
		Kind:                model.EnterpriseTariffKindPrepaid,
		Status:              model.EnterpriseTariffStatusPending,
		EffectiveKey:        &recentKey,
		PackageTokens:       1000,
		CreatedTime:         now,
	}
	if err := model.DB.Create(&recentTariff).Error; err != nil {
		t.Fatalf("create recent tariff: %v", err)
	}

	changed, err := StartExpiredEnterprisePrepaidTariffs()
	if err != nil {
		t.Fatalf("start expired prepaid: %v", err)
	}
	if changed != 1 {
		t.Fatalf("changed = %d, want 1", changed)
	}
	var refreshedOld, refreshedRecent model.EnterpriseTariff
	_ = model.DB.First(&refreshedOld, "id = ?", oldTariff.Id).Error
	_ = model.DB.First(&refreshedRecent, "id = ?", recentTariff.Id).Error
	if refreshedOld.Status != model.EnterpriseTariffStatusActive || refreshedOld.StartedAt == 0 {
		t.Fatalf("old prepaid not activated: %#v", refreshedOld)
	}
	if refreshedRecent.Status != model.EnterpriseTariffStatusPending || refreshedRecent.StartedAt != 0 {
		t.Fatalf("recent prepaid should stay pending: %#v", refreshedRecent)
	}
}

func TestGenerateEnterpriseBillIdempotentAndVoidRegenerate(t *testing.T) {
	setupEnterpriseTestDB(t)
	account := createEnterpriseFixture(t)
	start, end := int64(1000), int64(2000)

	usage := model.EnterpriseUsage{
		RequestId:           "req_bill",
		EnterpriseAccountId: account.Id,
		UserId:              account.UserId,
		ModelName:           "gpt-test",
		InputTokens:         100,
		TotalTokens:         100,
		AmountCents:         123,
		CreatedAt:           1500,
	}
	if err := model.DB.Create(&usage).Error; err != nil {
		t.Fatalf("create usage: %v", err)
	}
	split := model.EnterpriseUsageSplit{
		EnterpriseUsageId:   usage.Id,
		EnterpriseAccountId: account.Id,
		TariffKind:          model.EnterpriseTariffKindPayGo,
		ModelName:           "gpt-test",
		Tokens:              100,
		AmountCents:         123,
		CreatedAt:           1500,
	}
	if err := model.DB.Create(&split).Error; err != nil {
		t.Fatalf("create usage split: %v", err)
	}

	first, err := GenerateEnterpriseBill(account.Id, start, end, false)
	if err != nil {
		t.Fatalf("generate first bill: %v", err)
	}
	second, err := GenerateEnterpriseBill(account.Id, start, end, false)
	if err != nil {
		t.Fatalf("generate second bill: %v", err)
	}
	if first.Id != second.Id {
		t.Fatalf("expected idempotent bill id %d, got %d", first.Id, second.Id)
	}
	if first.TotalAmountCents != 123 || first.TotalTokens != 100 {
		t.Fatalf("unexpected bill totals: %#v", first)
	}

	third, err := GenerateEnterpriseBill(account.Id, start, end, true)
	if err != nil {
		t.Fatalf("void regenerate bill: %v", err)
	}
	if third.Id == first.Id {
		t.Fatalf("void regenerate should create a new bill")
	}
	var voided model.EnterpriseBill
	if err := model.DB.First(&voided, "id = ?", first.Id).Error; err != nil {
		t.Fatalf("load voided bill: %v", err)
	}
	if voided.Status != model.EnterpriseBillStatusVoided {
		t.Fatalf("first bill status = %s, want voided", voided.Status)
	}

	if err := model.DB.Model(third).Updates(map[string]any{"status": model.EnterpriseBillStatusAcked}).Error; err != nil {
		t.Fatalf("ack third bill: %v", err)
	}
	if _, err := GenerateEnterpriseBill(account.Id, start, end, true); err == nil {
		t.Fatal("expected acked bill void regenerate to fail")
	}
}

func TestEnterpriseTaskSettlementDoesNotTouchLegacyQuota(t *testing.T) {
	setupEnterpriseTestDB(t)
	account := createEnterpriseFixture(t)
	if err := model.DB.Model(&model.User{}).Where("id = ?", account.UserId).Update("quota", 1000).Error; err != nil {
		t.Fatalf("set user quota: %v", err)
	}
	token := model.Token{
		Id:          99,
		UserId:      account.UserId,
		Key:         "sk-enterprise-task",
		Name:        "enterprise-task",
		Status:      common.TokenStatusEnabled,
		RemainQuota: 1000,
	}
	if err := model.DB.Create(&token).Error; err != nil {
		t.Fatalf("create token: %v", err)
	}
	key := model.BuildEnterpriseTariffEffectiveKey(account.Id, "gpt-test", model.EnterpriseTariffKindPayGo)
	tariff := model.EnterpriseTariff{
		EnterpriseAccountId: account.Id,
		ModelName:           "gpt-test",
		Kind:                model.EnterpriseTariffKindPayGo,
		Status:              model.EnterpriseTariffStatusEnabled,
		EffectiveKey:        &key,
		InputPriceCents:     1000000,
	}
	if err := model.DB.Create(&tariff).Error; err != nil {
		t.Fatalf("create paygo tariff: %v", err)
	}
	task := &model.Task{
		TaskID:    "task_enterprise",
		UserId:    account.UserId,
		ChannelId: 7,
		Quota:     500,
		Group:     "default",
		Status:    model.TaskStatusSuccess,
		Properties: model.Properties{
			OriginModelName: "gpt-test",
		},
		PrivateData: model.TaskPrivateData{
			BillingSource: BillingSourceEnterprise,
			TokenId:       token.Id,
			BillingContext: &model.TaskBillingContext{
				OriginModelName: "gpt-test",
			},
		},
	}

	settleTaskBillingOnComplete(context.Background(), enterpriseTestTaskAdaptor{}, task, &relaycommon.TaskInfo{TotalTokens: 200})

	var user model.User
	if err := model.DB.Select("quota").First(&user, "id = ?", account.UserId).Error; err != nil {
		t.Fatalf("load user: %v", err)
	}
	if user.Quota != 1000 {
		t.Fatalf("user quota = %d, want unchanged 1000", user.Quota)
	}
	var refreshedToken model.Token
	if err := model.DB.Select("remain_quota").First(&refreshedToken, "id = ?", token.Id).Error; err != nil {
		t.Fatalf("load token: %v", err)
	}
	if refreshedToken.RemainQuota != 1000 {
		t.Fatalf("token quota = %d, want unchanged 1000", refreshedToken.RemainQuota)
	}
	var usageCount int64
	if err := model.DB.Model(&model.EnterpriseUsage{}).Where("request_id = ?", task.TaskID).Count(&usageCount).Error; err != nil {
		t.Fatalf("count enterprise usage: %v", err)
	}
	if usageCount != 1 {
		t.Fatalf("enterprise usage count = %d, want 1", usageCount)
	}
	var log model.Log
	if err := model.LOG_DB.Order("id desc").First(&log).Error; err != nil {
		t.Fatalf("load task billing log: %v", err)
	}
	if log.Quota != 0 {
		t.Fatalf("task log quota = %d, want 0", log.Quota)
	}
	if log.Other == "" {
		t.Fatal("expected task log other info")
	}
}

func TestPreviousEnterpriseBillingPeriod(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	start, end := PreviousEnterpriseBillingPeriod(time.Date(2026, 5, 12, 12, 0, 0, 0, loc))
	wantStart := time.Date(2026, 3, 27, 0, 0, 0, 0, loc).Unix()
	wantEnd := time.Date(2026, 4, 27, 0, 0, 0, 0, loc).Unix()
	if start != wantStart || end != wantEnd {
		t.Fatalf("period = %d-%d, want %d-%d", start, end, wantStart, wantEnd)
	}
}
