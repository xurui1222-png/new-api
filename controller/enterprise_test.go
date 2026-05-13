package controller

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type enterpriseAPIResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

func setupEnterpriseControllerTestDB(t *testing.T) {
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

func performEnterpriseRequest(t *testing.T, method string, path string, body any, idempotencyKey string, handler gin.HandlerFunc, params ...gin.Param) (*httptest.ResponseRecorder, enterpriseAPIResponse) {
	t.Helper()
	payload, err := common.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(method, path, bytes.NewReader(payload))
	ctx.Request.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		ctx.Request.Header.Set("Idempotency-Key", idempotencyKey)
	}
	ctx.Params = params
	handler(ctx)

	var response enterpriseAPIResponse
	if err := common.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response %q: %v", recorder.Body.String(), err)
	}
	return recorder, response
}

func createEnterpriseControllerUser(t *testing.T) model.User {
	t.Helper()
	user := model.User{
		Username: "cmp-user",
		Password: "password",
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}
	if err := model.DB.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user
}

func TestEnterpriseCMPIdempotencyReplayAndConflict(t *testing.T) {
	setupEnterpriseControllerTestDB(t)
	user := createEnterpriseControllerUser(t)

	body := gin.H{"user_id": user.Id, "cmp_account_id": "cmp_api"}
	_, first := performEnterpriseRequest(t, http.MethodPost, "/api/enterprise/cmp/accounts/open", body, "idem-open", EnterpriseOpenAccount)
	if !first.Success {
		t.Fatalf("first open failed: %s", first.Message)
	}
	_, replay := performEnterpriseRequest(t, http.MethodPost, "/api/enterprise/cmp/accounts/open", body, "idem-open", EnterpriseOpenAccount)
	if !replay.Success {
		t.Fatalf("idempotent replay failed: %s", replay.Message)
	}
	var count int64
	if err := model.DB.Model(&model.EnterpriseAccount{}).Count(&count).Error; err != nil {
		t.Fatalf("count accounts: %v", err)
	}
	if count != 1 {
		t.Fatalf("account count = %d, want 1", count)
	}

	_, conflict := performEnterpriseRequest(t, http.MethodPost, "/api/enterprise/cmp/accounts/open", gin.H{"user_id": user.Id, "cmp_account_id": "cmp_other"}, "idem-open", EnterpriseOpenAccount)
	if conflict.Success {
		t.Fatal("expected idempotency conflict for different body")
	}
}

func TestEnterpriseCMPTariffDuplicateAndBillAckLifecycle(t *testing.T) {
	setupEnterpriseControllerTestDB(t)
	user := createEnterpriseControllerUser(t)
	_, openResp := performEnterpriseRequest(t, http.MethodPost, "/api/enterprise/cmp/accounts/open", gin.H{"user_id": user.Id, "cmp_account_id": "cmp_bill"}, "idem-account", EnterpriseOpenAccount)
	if !openResp.Success {
		t.Fatalf("open account failed: %s", openResp.Message)
	}
	_, modelsResp := performEnterpriseRequest(t, http.MethodPut, "/api/enterprise/cmp/accounts/cmp_bill/models", gin.H{"models": []string{"gpt-test"}}, "idem-models", EnterpriseUpdateAccountModels, gin.Param{Key: "cmp_account_id", Value: "cmp_bill"})
	if !modelsResp.Success {
		t.Fatalf("update models failed: %s", modelsResp.Message)
	}

	tariffBody := gin.H{
		"cmp_account_id":     "cmp_bill",
		"model_name":         "gpt-test",
		"kind":               model.EnterpriseTariffKindPayGo,
		"status":             model.EnterpriseTariffStatusEnabled,
		"input_price_cents":  1000000,
		"output_price_cents": 1000000,
	}
	_, tariffResp := performEnterpriseRequest(t, http.MethodPost, "/api/enterprise/cmp/tariffs", tariffBody, "idem-tariff", EnterpriseCreateTariff)
	if !tariffResp.Success {
		t.Fatalf("create tariff failed: %s", tariffResp.Message)
	}
	_, duplicate := performEnterpriseRequest(t, http.MethodPost, "/api/enterprise/cmp/tariffs", tariffBody, "idem-tariff-duplicate", EnterpriseCreateTariff)
	if duplicate.Success {
		t.Fatal("expected duplicate effective tariff to fail")
	}

	account, err := model.GetEnterpriseAccountByCMP("cmp_bill")
	if err != nil {
		t.Fatalf("load account: %v", err)
	}
	usage := model.EnterpriseUsage{
		RequestId:           "req_cmp_bill",
		EnterpriseAccountId: account.Id,
		UserId:              account.UserId,
		ModelName:           "gpt-test",
		InputTokens:         100,
		TotalTokens:         100,
		AmountCents:         100,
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
		AmountCents:         100,
		CreatedAt:           1500,
	}
	if err := model.DB.Create(&split).Error; err != nil {
		t.Fatalf("create split: %v", err)
	}

	_, billResp := performEnterpriseRequest(t, http.MethodPost, "/api/enterprise/cmp/bills/generate", gin.H{
		"cmp_account_id": "cmp_bill",
		"period_start":   1000,
		"period_end":     2000,
	}, "idem-bill", EnterpriseGenerateBill)
	if !billResp.Success {
		t.Fatalf("generate bill failed: %s", billResp.Message)
	}
	var bill model.EnterpriseBill
	if err := model.DB.First(&bill, "enterprise_account_id = ?", account.Id).Error; err != nil {
		t.Fatalf("load bill: %v", err)
	}
	_, ackResp := performEnterpriseRequest(t, http.MethodPost, "/api/enterprise/cmp/bills/1/ack", gin.H{}, "idem-ack", EnterpriseAckBill, gin.Param{Key: "bill_id", Value: "1"})
	if !ackResp.Success {
		t.Fatalf("ack bill failed: %s", ackResp.Message)
	}
	_, regenerate := performEnterpriseRequest(t, http.MethodPost, "/api/enterprise/cmp/bills/generate", gin.H{
		"cmp_account_id":      "cmp_bill",
		"period_start":        1000,
		"period_end":          2000,
		"void_and_regenerate": true,
	}, "idem-bill-regen", EnterpriseGenerateBill)
	if regenerate.Success {
		t.Fatal("expected acked bill regenerate to fail")
	}
}

func TestEnterpriseUserResponsesIncludeSummary(t *testing.T) {
	setupEnterpriseControllerTestDB(t)
	user := createEnterpriseControllerUser(t)
	account := model.EnterpriseAccount{
		UserId:              user.Id,
		CMPAccountId:        "cmp_summary",
		VirtualId:           "virtual_summary",
		EnterpriseUserId:    "enterprise_user_summary",
		Status:              model.EnterpriseAccountStatusEnabled,
		GracePeriodDays:     5,
		OverageLimitCents:   12345,
		CurrentOverageCents: 2345,
	}
	if err := model.DB.Create(&account).Error; err != nil {
		t.Fatalf("create enterprise account: %v", err)
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/user/"+strconv.Itoa(user.Id), nil)
	ctx.Params = gin.Params{gin.Param{Key: "id", Value: strconv.Itoa(user.Id)}}
	ctx.Set("role", common.RoleRootUser)
	GetUser(ctx)

	var response struct {
		Success bool `json:"success"`
		Data    struct {
			Id                int                      `json:"id"`
			EnterpriseAccount *model.EnterpriseAccount `json:"enterprise_account"`
		} `json:"data"`
	}
	if err := common.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal get user response %q: %v", recorder.Body.String(), err)
	}
	if !response.Success {
		t.Fatalf("get user failed: %s", recorder.Body.String())
	}
	if response.Data.EnterpriseAccount == nil {
		t.Fatalf("expected enterprise_account in user response: %s", recorder.Body.String())
	}
	if response.Data.EnterpriseAccount.CMPAccountId != "cmp_summary" {
		t.Fatalf("cmp_account_id = %q", response.Data.EnterpriseAccount.CMPAccountId)
	}

	recorder = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	ctx.Set("id", user.Id)
	ctx.Set("role", user.Role)
	GetSelf(ctx)

	var selfResponse struct {
		Success bool `json:"success"`
		Data    struct {
			IsEnterpriseUser  bool                     `json:"is_enterprise_user"`
			EnterpriseAccount *model.EnterpriseAccount `json:"enterprise_account"`
		} `json:"data"`
	}
	if err := common.Unmarshal(recorder.Body.Bytes(), &selfResponse); err != nil {
		t.Fatalf("unmarshal self response %q: %v", recorder.Body.String(), err)
	}
	if !selfResponse.Success {
		t.Fatalf("get self failed: %s", recorder.Body.String())
	}
	if !selfResponse.Data.IsEnterpriseUser || selfResponse.Data.EnterpriseAccount == nil {
		t.Fatalf("expected enterprise self summary: %s", recorder.Body.String())
	}
}

func TestEnterpriseBillingSourceLogFilter(t *testing.T) {
	setupEnterpriseControllerTestDB(t)
	logs := []model.Log{
		{
			UserId:    1,
			Type:      model.LogTypeConsume,
			CreatedAt: 100,
			Other:     `{"billing_source":"enterprise","enterprise_usage_id":7}`,
		},
		{
			UserId:    1,
			Type:      model.LogTypeConsume,
			CreatedAt: 101,
			Other:     `{"billing_source":"wallet"}`,
		},
	}
	if err := model.LOG_DB.Create(&logs).Error; err != nil {
		t.Fatalf("create logs: %v", err)
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/log?billing_source=enterprise", nil)
	GetAllLogs(ctx)

	var response struct {
		Success bool `json:"success"`
		Data    struct {
			Items []model.Log `json:"items"`
			Total int         `json:"total"`
		} `json:"data"`
	}
	if err := common.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal logs response %q: %v", recorder.Body.String(), err)
	}
	if !response.Success {
		t.Fatalf("get logs failed: %s", recorder.Body.String())
	}
	if response.Data.Total != 1 || len(response.Data.Items) != 1 {
		t.Fatalf("expected one enterprise log, got total=%d items=%d body=%s", response.Data.Total, len(response.Data.Items), recorder.Body.String())
	}
	if !strings.Contains(response.Data.Items[0].Other, `"billing_source":"enterprise"`) {
		t.Fatalf("expected enterprise log, got %q", response.Data.Items[0].Other)
	}
}
