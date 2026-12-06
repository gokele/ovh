package handlers

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
	ovhsdk "github.com/ovh/go-ovh/ovh"

	"github.com/ovh-buy/server/internal/app"
)

type renewalOptionService struct {
	serviceBilling
	ServiceID       int64 `json:"serviceId"`
	ParentServiceID int64 `json:"parentServiceId"`
	Resource        struct {
		Product struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"product"`
	} `json:"resource"`
}

func (s renewalOptionService) mode() string {
	if s.Billing.Renew != nil {
		return s.Billing.Renew.Current.Mode
	}
	return ""
}

func (s renewalOptionService) canEnableAutoRenewal() bool {
	return s.mode() == "manual" && slices.Contains(s.Billing.Renew.Capacities.Mode, "automatic") &&
		!slices.ContainsFunc(s.Billing.Lifecycle.Current.PendingActions, func(action string) bool {
			switch action {
			case "terminate", TerminationAtExpiration, TerminationAtEngagement, "deleteAtExpiration":
				return true
			}
			return false
		}) && s.Billing.Lifecycle.Current.TerminationDate == ""
}

func listRenewalOptions(ctx context.Context, client *ovhsdk.Client, parentID int64) ([]renewalOptionService, error) {
	var options []renewalOptionService
	err := client.GetWithContext(ctx, fmt.Sprintf("/services/%d/options", parentID), &options)
	return options, err
}

func GetRenewalOptions(state *app.State) gin.HandlerFunc {
	return func(c *gin.Context) {
		client, err := ovhClientFor(state, c)
		if err != nil {
			noOVHResp(c)
			return
		}
		id, err := serviceIDForDedicated(client, c.Param("service_name"))
		if err != nil {
			respondOVHError(c, err)
			return
		}
		options, err := listRenewalOptions(c.Request.Context(), client, id)
		if err != nil {
			respondOVHError(c, err)
			return
		}
		out := make([]gin.H, 0, len(options))
		for _, option := range options {
			if option.ServiceID <= 0 || option.ServiceID == id || (option.ParentServiceID != 0 && option.ParentServiceID != id) {
				continue
			}
			out = append(out, gin.H{
				"id": strconv.FormatInt(option.ServiceID, 10), "name": option.Resource.Product.Name,
				"description": option.Resource.Product.Description, "mode": option.mode(),
				"canEnableAutoRenewal": option.canEnableAutoRenewal(),
			})
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "options": out})
	}
}

func EnableOptionAutoRenewal(state *app.State) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("option_id"), 10, 64)
		var body struct {
			Confirm bool `json:"confirm"`
		}
		if err != nil || id <= 0 || c.ShouldBindJSON(&body) != nil || !body.Confirm || c.Query("account") == "" {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "code": "OPTION_RENEWAL_INVALID", "error": "请明确选择账户和附加服务，并确认开启自动续费"})
			return
		}
		client, err := ovhClientFor(state, c)
		if err != nil {
			noOVHResp(c)
			return
		}
		parentID, err := serviceIDForDedicated(client, c.Param("service_name"))
		if err != nil {
			respondOVHError(c, err)
			return
		}
		ctx := c.Request.Context()
		options, err := listRenewalOptions(ctx, client, parentID)
		if err != nil {
			respondOVHError(c, err)
			return
		}
		belongs := func(s renewalOptionService) bool {
			return id != parentID && s.ServiceID == id && (s.ParentServiceID == 0 || s.ParentServiceID == parentID)
		}
		if !slices.ContainsFunc(options, belongs) {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "code": "OPTION_RENEWAL_NOT_FOUND", "error": "该项目不在当前服务器的附加服务列表内"})
			return
		}
		path := fmt.Sprintf("/services/%d", id)
		var option renewalOptionService
		if err := client.GetWithContext(ctx, path, &option); err != nil {
			respondOVHError(c, err)
			return
		}
		if !belongs(option) || option.ParentServiceID != parentID {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "code": "OPTION_RENEWAL_NOT_FOUND", "error": "无法确认该项目属于当前服务器"})
			return
		}
		if option.mode() == "automatic" {
			c.JSON(http.StatusOK, gin.H{"success": true, "verified": true})
			return
		}
		if !option.canEnableAutoRenewal() {
			c.JSON(http.StatusConflict, gin.H{"success": false, "code": "RENEWAL_MODE_UNAVAILABLE", "error": "OVH 当前未允许该服务开启自动续费"})
			return
		}
		if err := client.PutWithContext(ctx, path, gin.H{"renew": gin.H{"mode": "automatic"}}, nil); err != nil {
			respondOVHError(c, err)
			return
		}
		var updated renewalOptionService
		err = client.GetWithContext(ctx, path, &updated)
		verified := err == nil && updated.ServiceID == id && updated.ParentServiceID == parentID && updated.mode() == "automatic"
		c.JSON(http.StatusOK, gin.H{"success": true, "verified": verified})
	}
}
