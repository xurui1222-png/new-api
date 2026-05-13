package controller

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type enterpriseOpenAccountRequest struct {
	UserId            int    `json:"user_id"`
	CMPAccountId      string `json:"cmp_account_id"`
	VirtualId         string `json:"virtual_id"`
	EnterpriseUserId  string `json:"enterprise_user_id"`
	GracePeriodDays   int    `json:"grace_period_days"`
	OverageLimitCents int64  `json:"overage_limit_cents"`
	Config            any    `json:"config"`
}

type enterpriseCloseAccountRequest struct {
	CMPAccountId string `json:"cmp_account_id"`
}

type enterpriseModelsRequest struct {
	Models []string `json:"models"`
}

type enterpriseTokenRequest struct {
	Name               string  `json:"name"`
	ExpiredTime        int64   `json:"expired_time"`
	ModelLimitsEnabled bool    `json:"model_limits_enabled"`
	ModelLimits        string  `json:"model_limits"`
	AllowIps           *string `json:"allow_ips"`
	Group              string  `json:"group"`
	CrossGroupRetry    bool    `json:"cross_group_retry"`
	Status             int     `json:"status"`
}

type enterpriseTariffRequest struct {
	CMPAccountId      string `json:"cmp_account_id"`
	ModelName         string `json:"model_name"`
	Kind              string `json:"kind"`
	Status            string `json:"status"`
	Currency          string `json:"currency"`
	PackageTokens     int64  `json:"package_tokens"`
	InputPriceCents   int64  `json:"input_price_cents"`
	OutputPriceCents  int64  `json:"output_price_cents"`
	OveragePriceCents int64  `json:"overage_price_cents"`
	ExpiresAt         int64  `json:"expires_at"`
	Snapshot          any    `json:"snapshot"`
}

type enterpriseGenerateBillRequest struct {
	CMPAccountId      string `json:"cmp_account_id"`
	AccountId         int    `json:"account_id"`
	PeriodStart       int64  `json:"period_start"`
	PeriodEnd         int64  `json:"period_end"`
	VoidAndRegenerate bool   `json:"void_and_regenerate"`
}

func enterpriseWriteBody(c *gin.Context) ([]byte, string, bool) {
	key := c.GetHeader("Idempotency-Key")
	if key == "" {
		return nil, "", false
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		c.Abort()
		return nil, "", true
	}
	body, err := storage.Bytes()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		c.Abort()
		return nil, "", true
	}
	hash := service.EnterpriseIdempotencyHash(body)
	record, replay, err := service.EnterpriseIdempotencyReplay(c.FullPath(), key, hash)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		c.Abort()
		return nil, "", true
	}
	if replay {
		c.Data(record.StatusCode, "application/json; charset=utf-8", []byte(record.Response))
		c.Abort()
		return nil, "", true
	}
	return body, hash, false
}

func enterpriseSuccess(c *gin.Context, requestHash string, data any) {
	response := gin.H{"success": true, "message": "", "data": data}
	if err := service.SaveEnterpriseIdempotency(c.FullPath(), c.GetHeader("Idempotency-Key"), requestHash, http.StatusOK, response); err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, response)
}

func enterpriseBindJSON(c *gin.Context, v any) (string, bool) {
	body, hash, handled := enterpriseWriteBody(c)
	if handled {
		return "", false
	}
	if body != nil {
		if len(bytes.TrimSpace(body)) == 0 {
			return hash, true
		}
		if err := common.Unmarshal(body, v); err != nil {
			common.ApiError(c, err)
			return "", false
		}
		return hash, true
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		common.ApiError(c, err)
		return "", false
	}
	requestBody, err := storage.Bytes()
	if err != nil {
		common.ApiError(c, err)
		return "", false
	}
	if len(bytes.TrimSpace(requestBody)) == 0 {
		return "", true
	}
	if err := common.UnmarshalBodyReusable(c, v); err != nil {
		common.ApiError(c, err)
		return "", false
	}
	return "", true
}

func normalizeEnterpriseModels(models []string) []string {
	seen := make(map[string]bool, len(models))
	out := make([]string, 0, len(models))
	for _, modelName := range models {
		modelName = strings.TrimSpace(modelName)
		if modelName == "" || seen[modelName] {
			continue
		}
		seen[modelName] = true
		out = append(out, modelName)
	}
	return out
}

func EnterpriseOpenAccount(c *gin.Context) {
	var req enterpriseOpenAccountRequest
	hash, ok := enterpriseBindJSON(c, &req)
	if !ok {
		return
	}
	if req.UserId <= 0 || strings.TrimSpace(req.CMPAccountId) == "" {
		common.ApiErrorMsg(c, "user_id and cmp_account_id are required")
		return
	}
	var user model.User
	if err := model.DB.First(&user, "id = ?", req.UserId).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	config := ""
	if req.Config != nil {
		b, err := common.Marshal(req.Config)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		config = string(b)
	}
	graceDays := req.GracePeriodDays
	if graceDays <= 0 {
		graceDays = 3
	}
	account := model.EnterpriseAccount{
		UserId:            req.UserId,
		CMPAccountId:      strings.TrimSpace(req.CMPAccountId),
		VirtualId:         strings.TrimSpace(req.VirtualId),
		EnterpriseUserId:  strings.TrimSpace(req.EnterpriseUserId),
		Status:            model.EnterpriseAccountStatusEnabled,
		GracePeriodDays:   graceDays,
		OverageLimitCents: req.OverageLimitCents,
		Config:            config,
	}
	err := model.DB.Where("user_id = ? OR cmp_account_id = ?", req.UserId, account.CMPAccountId).
		Assign(map[string]any{
			"cmp_account_id":      account.CMPAccountId,
			"virtual_id":          account.VirtualId,
			"enterprise_user_id":  account.EnterpriseUserId,
			"status":              account.Status,
			"grace_period_days":   account.GracePeriodDays,
			"overage_limit_cents": account.OverageLimitCents,
			"config":              account.Config,
		}).
		FirstOrCreate(&account).Error
	if err != nil {
		common.ApiError(c, err)
		return
	}
	enterpriseSuccess(c, hash, account)
}

func EnterpriseCloseAccount(c *gin.Context) {
	var req enterpriseCloseAccountRequest
	hash, ok := enterpriseBindJSON(c, &req)
	if !ok {
		return
	}
	cmpAccountId := strings.TrimSpace(req.CMPAccountId)
	if cmpAccountId == "" {
		common.ApiErrorMsg(c, "cmp_account_id is required")
		return
	}
	account, err := model.GetEnterpriseAccountByCMP(cmpAccountId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	account.Status = model.EnterpriseAccountStatusDisabled
	if err := model.DB.Model(account).Update("status", account.Status).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	_ = model.InvalidateUserTokensCache(account.UserId)
	enterpriseSuccess(c, hash, account)
}

func EnterpriseGetAccount(c *gin.Context) {
	account, err := model.GetEnterpriseAccountByCMP(c.Param("cmp_account_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	models, _ := model.GetEnterpriseGrantedModels(account.Id)
	common.ApiSuccess(c, gin.H{"account": account, "models": models})
}

func EnterpriseUpdateAccountModels(c *gin.Context) {
	var req enterpriseModelsRequest
	hash, ok := enterpriseBindJSON(c, &req)
	if !ok {
		return
	}
	account, err := model.GetEnterpriseAccountByCMP(c.Param("cmp_account_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	models := normalizeEnterpriseModels(req.Models)
	if err := model.UpsertEnterpriseModelGrants(account.Id, models); err != nil {
		common.ApiError(c, err)
		return
	}
	enterpriseSuccess(c, hash, gin.H{"account": account, "models": models})
}

func EnterpriseListTokens(c *gin.Context) {
	account, err := model.GetEnterpriseAccountByCMP(c.Param("cmp_account_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo := common.GetPageQuery(c)
	tokens, err := model.GetAllUserTokens(account.UserId, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	total, _ := model.CountUserTokens(account.UserId)
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(buildMaskedTokenResponses(tokens))
	common.ApiSuccess(c, pageInfo)
}

func EnterpriseCreateToken(c *gin.Context) {
	var req enterpriseTokenRequest
	hash, ok := enterpriseBindJSON(c, &req)
	if !ok {
		return
	}
	account, err := model.GetEnterpriseAccountByCMP(c.Param("cmp_account_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.EnterpriseTokenModelsAllowed(account.UserId, req.ModelLimitsEnabled, req.ModelLimits); err != nil {
		common.ApiError(c, err)
		return
	}
	key, err := common.GenerateKey()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token := model.Token{
		UserId:             account.UserId,
		Name:               req.Name,
		Key:                key,
		Status:             common.TokenStatusEnabled,
		CreatedTime:        common.GetTimestamp(),
		AccessedTime:       common.GetTimestamp(),
		ExpiredTime:        req.ExpiredTime,
		RemainQuota:        0,
		UnlimitedQuota:     true,
		ModelLimitsEnabled: req.ModelLimitsEnabled,
		ModelLimits:        req.ModelLimits,
		AllowIps:           req.AllowIps,
		Group:              req.Group,
		CrossGroupRetry:    req.CrossGroupRetry,
	}
	if token.ExpiredTime == 0 {
		token.ExpiredTime = -1
	}
	if err := token.Insert(); err != nil {
		common.ApiError(c, err)
		return
	}
	enterpriseSuccess(c, hash, buildMaskedTokenResponse(&token))
}

func EnterpriseUpdateToken(c *gin.Context) {
	var req enterpriseTokenRequest
	hash, ok := enterpriseBindJSON(c, &req)
	if !ok {
		return
	}
	account, err := model.GetEnterpriseAccountByCMP(c.Param("cmp_account_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	tokenId, err := strconv.Atoi(c.Param("token_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token, err := model.GetTokenByIds(tokenId, account.UserId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.EnterpriseTokenModelsAllowed(account.UserId, req.ModelLimitsEnabled, req.ModelLimits); err != nil {
		common.ApiError(c, err)
		return
	}
	token.Name = req.Name
	token.ExpiredTime = req.ExpiredTime
	token.ModelLimitsEnabled = req.ModelLimitsEnabled
	token.ModelLimits = req.ModelLimits
	token.AllowIps = req.AllowIps
	token.Group = req.Group
	token.CrossGroupRetry = req.CrossGroupRetry
	token.RemainQuota = 0
	token.UnlimitedQuota = true
	if req.Status != 0 {
		token.Status = req.Status
	}
	if err := token.Update(); err != nil {
		common.ApiError(c, err)
		return
	}
	enterpriseSuccess(c, hash, buildMaskedTokenResponse(token))
}

func EnterpriseDisableToken(c *gin.Context) {
	enterpriseSetTokenStatus(c, common.TokenStatusDisabled)
}

func EnterpriseDeleteToken(c *gin.Context) {
	hash, ok := enterpriseBindJSON(c, &struct{}{})
	if !ok {
		return
	}
	account, err := model.GetEnterpriseAccountByCMP(c.Param("cmp_account_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	tokenId, err := strconv.Atoi(c.Param("token_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DeleteTokenById(tokenId, account.UserId); err != nil {
		common.ApiError(c, err)
		return
	}
	enterpriseSuccess(c, hash, gin.H{"deleted": true})
}

func enterpriseSetTokenStatus(c *gin.Context, status int) {
	hash, ok := enterpriseBindJSON(c, &struct{}{})
	if !ok {
		return
	}
	account, err := model.GetEnterpriseAccountByCMP(c.Param("cmp_account_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	tokenId, err := strconv.Atoi(c.Param("token_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token, err := model.GetTokenByIds(tokenId, account.UserId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	token.Status = status
	if err := token.Update(); err != nil {
		common.ApiError(c, err)
		return
	}
	enterpriseSuccess(c, hash, buildMaskedTokenResponse(token))
}

func EnterpriseListTariffs(c *gin.Context) {
	tx := model.DB.Model(&model.EnterpriseTariff{})
	if cmpAccountId := c.Query("cmp_account_id"); cmpAccountId != "" {
		account, err := model.GetEnterpriseAccountByCMP(cmpAccountId)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		tx = tx.Where("enterprise_account_id = ?", account.Id)
	}
	var tariffs []model.EnterpriseTariff
	if err := tx.Order("id desc").Find(&tariffs).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, tariffs)
}

func EnterpriseCreateTariff(c *gin.Context) {
	var req enterpriseTariffRequest
	hash, ok := enterpriseBindJSON(c, &req)
	if !ok {
		return
	}
	account, err := model.GetEnterpriseAccountByCMP(req.CMPAccountId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	tariff, err := buildEnterpriseTariff(account.Id, req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DB.Create(&tariff).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	enterpriseSuccess(c, hash, tariff)
}

func EnterpriseUpdateTariff(c *gin.Context) {
	var req enterpriseTariffRequest
	hash, ok := enterpriseBindJSON(c, &req)
	if !ok {
		return
	}
	id, err := strconv.Atoi(c.Param("tariff_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var tariff model.EnterpriseTariff
	if err := model.DB.First(&tariff, "id = ?", id).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	updated, err := buildEnterpriseTariff(tariff.EnterpriseAccountId, req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	updated.Id = tariff.Id
	if err := model.DB.Model(&tariff).Select("*").Updates(updated).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	enterpriseSuccess(c, hash, updated)
}

func EnterpriseDisableTariff(c *gin.Context) {
	hash, ok := enterpriseBindJSON(c, &struct{}{})
	if !ok {
		return
	}
	id, err := strconv.Atoi(c.Param("tariff_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DB.Model(&model.EnterpriseTariff{}).Where("id = ?", id).
		Updates(map[string]any{"status": model.EnterpriseTariffStatusDisabled, "effective_key": nil}).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	enterpriseSuccess(c, hash, gin.H{"disabled": true})
}

func buildEnterpriseTariff(accountId int, req enterpriseTariffRequest) (model.EnterpriseTariff, error) {
	req.ModelName = strings.TrimSpace(req.ModelName)
	req.Kind = strings.TrimSpace(req.Kind)
	req.Status = strings.TrimSpace(req.Status)
	if req.ModelName == "" || req.Kind == "" || req.Status == "" {
		return model.EnterpriseTariff{}, errors.New("model_name, kind and status are required")
	}
	if req.Currency == "" {
		req.Currency = "CNY"
	}
	snapshot := ""
	if req.Snapshot != nil {
		b, err := common.Marshal(req.Snapshot)
		if err != nil {
			return model.EnterpriseTariff{}, err
		}
		snapshot = string(b)
	}
	tariff := model.EnterpriseTariff{
		EnterpriseAccountId: accountId,
		ModelName:           req.ModelName,
		Kind:                req.Kind,
		Status:              req.Status,
		Currency:            req.Currency,
		PackageTokens:       req.PackageTokens,
		InputPriceCents:     req.InputPriceCents,
		OutputPriceCents:    req.OutputPriceCents,
		OveragePriceCents:   req.OveragePriceCents,
		ExpiresAt:           req.ExpiresAt,
		CreatedTime:         common.GetTimestamp(),
		Snapshot:            snapshot,
	}
	if model.IsEnterpriseTariffEffective(tariff.Kind, tariff.Status) {
		key := model.BuildEnterpriseTariffEffectiveKey(accountId, tariff.ModelName, tariff.Kind)
		tariff.EffectiveKey = &key
	}
	return tariff, nil
}

func EnterpriseAvailableModels(c *gin.Context) {
	account, err := model.GetEnterpriseAccountByCMP(c.Param("cmp_account_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	models, err := service.EnterpriseAvailableModels(account.UserId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, models)
}

func EnterpriseListBills(c *gin.Context) {
	tx := model.DB.Model(&model.EnterpriseBill{})
	if cmpAccountId := c.Query("cmp_account_id"); cmpAccountId != "" {
		account, err := model.GetEnterpriseAccountByCMP(cmpAccountId)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		tx = tx.Where("enterprise_account_id = ?", account.Id)
	}
	var bills []model.EnterpriseBill
	if err := tx.Order("id desc").Find(&bills).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, bills)
}

func EnterpriseGetBill(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("bill_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var bill model.EnterpriseBill
	if err := model.DB.First(&bill, "id = ?", id).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	var details []model.EnterpriseBillDetail
	if err := model.DB.Where("enterprise_bill_id = ?", bill.Id).Find(&details).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"bill": bill, "details": details})
}

func EnterpriseAckBill(c *gin.Context) {
	hash, ok := enterpriseBindJSON(c, &struct{}{})
	if !ok {
		return
	}
	id, err := strconv.Atoi(c.Param("bill_id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var bill model.EnterpriseBill
	if err := model.DB.First(&bill, "id = ?", id).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if bill.Status == model.EnterpriseBillStatusVoided {
		common.ApiErrorMsg(c, "voided bill cannot be acknowledged")
		return
	}
	if bill.Status != model.EnterpriseBillStatusAcked {
		bill.Status = model.EnterpriseBillStatusAcked
		bill.AckedAt = common.GetTimestamp()
		if err := model.DB.Model(&bill).Updates(map[string]any{"status": bill.Status, "acked_at": bill.AckedAt}).Error; err != nil {
			common.ApiError(c, err)
			return
		}
	}
	enterpriseSuccess(c, hash, bill)
}

func EnterpriseGenerateBill(c *gin.Context) {
	var req enterpriseGenerateBillRequest
	hash, ok := enterpriseBindJSON(c, &req)
	if !ok {
		return
	}
	if c.Query("account_id") != "" {
		accountId, err := strconv.Atoi(c.Query("account_id"))
		if err != nil {
			common.ApiError(c, err)
			return
		}
		req.AccountId = accountId
	}
	if c.Query("cmp_account_id") != "" {
		req.CMPAccountId = c.Query("cmp_account_id")
	}
	if c.Query("period_start") != "" {
		start, err := strconv.ParseInt(c.Query("period_start"), 10, 64)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		req.PeriodStart = start
	}
	if c.Query("period_end") != "" {
		end, err := strconv.ParseInt(c.Query("period_end"), 10, 64)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		req.PeriodEnd = end
	}
	if c.Query("void_and_regenerate") != "" {
		req.VoidAndRegenerate = strings.EqualFold(c.Query("void_and_regenerate"), "true") || c.Query("void_and_regenerate") == "1"
	}

	accountId := req.AccountId
	if strings.TrimSpace(req.CMPAccountId) != "" {
		account, err := model.GetEnterpriseAccountByCMP(strings.TrimSpace(req.CMPAccountId))
		if err != nil {
			common.ApiError(c, err)
			return
		}
		accountId = account.Id
	}
	start := req.PeriodStart
	end := req.PeriodEnd
	if start == 0 || end == 0 {
		start, end = service.PreviousEnterpriseBillingPeriod(time.Now())
	}

	bills, err := service.GenerateEnterpriseBills(accountId, start, end, req.VoidAndRegenerate)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "enterprise account not found")
		} else {
			common.ApiError(c, err)
		}
		return
	}
	enterpriseSuccess(c, hash, bills)
}
