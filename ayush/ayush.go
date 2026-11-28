package main

import (
	"context"
	"embed"
	"fmt"
	"strings"
	"valluvapp/dmodels/coremodel"
	"valluvapp/dmodels/hcpayermodel"
	"valluvapp/shared"
)

const (
	TENANT_MNEMONIC = "ayush"
	MODULE_NAME     = TENANT_MNEMONIC
)

//go:embed resources/*
var tenantResources embed.FS

// AyushInterceptor demonstrates a tenant-specific hook process for the "ayush" tenant.
// It runs in its own isolated executable (<vapps_dir>/ayush/ayush.exe), compiles strictly
// against valluvapp/shared and valluvapp/dmodels (zero core/logging/dmodelcore dependencies),
// and delegates all log output back to the parent vapps.exe logger over IPC.
type AyushInterceptor struct {
	shared.BaseInterceptor
}

func (a *AyushInterceptor) BeforeParse(ctx context.Context, req *shared.Request) shared.Err {
	userId, _ := shared.GetUserId(ctx)
	shared.LogInfoMsg(ctx, MODULE_NAME, "hook.before_parse", TENANT_MNEMONIC, userId, req.Method, req.Path)
	return nil
}

func (a *AyushInterceptor) AfterParse(ctx context.Context, req *shared.Request, segments []shared.Segment) shared.Err {
	segNames := make([]string, 0, len(segments))
	for _, s := range segments {
		if s.Selector != "" {
			segNames = append(segNames, fmt.Sprintf("%s(%s)", s.EntityName, s.Selector))
		} else {
			segNames = append(segNames, s.EntityName)
		}
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "hook.after_parse", req.Method, strings.Join(segNames, " -> "))
	return nil
}

func (a *AyushInterceptor) BeforeExecute(ctx context.Context, req *shared.Request, segments []shared.Segment, payload any) shared.Err {
	if payload == nil {
		shared.LogInfoMsg(ctx, MODULE_NAME, "hook.before_execute_empty", req.Method, req.Path)
		return nil
	}

	switch v := payload.(type) {
	case *hcpayermodel.Subscriber:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.subscriber", v.MemberNumber, v.FirstName, v.LastName)
	case *hcpayermodel.Claim:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.claim", v.ClaimNumber, v.TotalAmount, v.Status)
	case *hcpayermodel.Dependent:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.dependent", v.DependentNumber, v.Relationship)
	case *hcpayermodel.Policy:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.policy", v.PolicyNumber, v.PlanName)
	case *coremodel.ServiceRequest:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.service_request", v.RequestNumber, v.Title, v.Priority)
	default:
		shared.LogInfoMsg(ctx, MODULE_NAME, "hook.before_execute_generic", req.Method, req.Path, fmt.Sprintf("%T", payload))
	}
	return nil
}

func (a *AyushInterceptor) AfterExecute(ctx context.Context, req *shared.Request, segments []shared.Segment, result any, err shared.Err) {
	if err != nil {
		shared.LogWarningMsg(ctx, MODULE_NAME, "hook.after_execute_failed", req.Method, req.Path, err)
		return
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "hook.after_execute_success", req.Method, req.Path, fmt.Sprintf("%T", result))
}

// AyushServiceRequestHook enforces tenant-specific lifecycle policies on ServiceRequest.
type AyushServiceRequestHook struct {
	shared.BaseTypedEntityHook[coremodel.ServiceRequest]
}

func (h *AyushServiceRequestHook) BeforeCreate(ctx context.Context, req *coremodel.ServiceRequest) shared.Err {
	// Auto-default priority to NORMAL if not provided
	if req.Priority == "" {
		req.Priority = "NORMAL"
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "sr.priority_defaulted", req.Title, req.Priority)
	return nil
}

func (h *AyushServiceRequestHook) BeforeUpdate(ctx context.Context, before *coremodel.ServiceRequest, current *coremodel.ServiceRequest) shared.Err {
	// Enforce state transition rule: CLOSED requests cannot be reopened
	if before != nil && strings.EqualFold(before.Status, "CLOSED") && !strings.EqualFold(current.Status, "CLOSED") {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.sr_closed_reopen"))
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "sr.status_transition", current.Id, before.Status, current.Status)
	return nil
}

// AyushClaimHook enforces tenant-specific lifecycle policies on Claims.
type AyushClaimHook struct {
	shared.BaseTypedEntityHook[hcpayermodel.Claim]
}

func (h *AyushClaimHook) BeforeCreate(ctx context.Context, claim *hcpayermodel.Claim) shared.Err {
	if claim.TotalAmount < 0 {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.claim_negative_amount"))
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "claim.created", claim.ClaimNumber, claim.TotalAmount)
	return nil
}

func (h *AyushClaimHook) BeforeUpdate(ctx context.Context, before *hcpayermodel.Claim, current *hcpayermodel.Claim) shared.Err {
	if before != nil && strings.EqualFold(before.Status, "PAID") && !strings.EqualFold(current.Status, "PAID") {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.claim_paid_transition"))
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "claim.status_update", current.Id, before.Status, current.Status)
	return nil
}

func init() {
	_ = shared.RegisterTenantResourceFS(TENANT_MNEMONIC, MODULE_NAME, tenantResources)
	shared.RegisterTenantInterceptor(TENANT_MNEMONIC, &AyushInterceptor{})
	shared.RegisterTenantTypedEntityHook[coremodel.ServiceRequest](TENANT_MNEMONIC, &AyushServiceRequestHook{})
	shared.RegisterTenantTypedEntityHook[hcpayermodel.Claim](TENANT_MNEMONIC, &AyushClaimHook{})
}

func main() {
	shared.ServeTenantHooks()
}
