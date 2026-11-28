package main

import (
	"context"
	"embed"
	"fmt"
	"strings"
	"valluvapp/dmodels/coremodel"
	"valluvapp/dmodels/finrbankmodel"
	"valluvapp/shared"
)

const (
	TENANT_MNEMONIC = "selvam"
	MODULE_NAME     = TENANT_MNEMONIC
)

//go:embed resources/*
var tenantResources embed.FS

// SelvamInterceptor implements the tenant-specific hook process for the "selvam"
// retail banking tenant (<vapps_dir>/selvam/selvam.exe). It compiles strictly
// against valluvapp/shared and valluvapp/dmodels and streams structured logs
// back to the parent vapps.exe process over IPC.
type SelvamInterceptor struct {
	shared.BaseInterceptor
}

func (s *SelvamInterceptor) BeforeParse(ctx context.Context, req *shared.Request) shared.Err {
	userId, _ := shared.GetUserId(ctx)
	shared.LogInfoMsg(ctx, MODULE_NAME, "hook.before_parse", TENANT_MNEMONIC, userId, req.Method, req.Path)
	return nil
}

func (s *SelvamInterceptor) AfterParse(ctx context.Context, req *shared.Request, segments []shared.Segment) shared.Err {
	segNames := make([]string, 0, len(segments))
	for _, seg := range segments {
		if seg.Selector != "" {
			segNames = append(segNames, fmt.Sprintf("%s(%s)", seg.EntityName, seg.Selector))
		} else {
			segNames = append(segNames, seg.EntityName)
		}
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "hook.after_parse", req.Method, strings.Join(segNames, " -> "))
	return nil
}

func (s *SelvamInterceptor) BeforeExecute(ctx context.Context, req *shared.Request, segments []shared.Segment, payload any) shared.Err {
	if payload == nil {
		shared.LogInfoMsg(ctx, MODULE_NAME, "hook.before_execute_empty", req.Method, req.Path)
		return nil
	}

	switch v := payload.(type) {
	case *finrbankmodel.Customer:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.customer", v.CIF, v.FirstName, v.LastName)
	case *finrbankmodel.Account:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.account", v.AccountNumber, v.AccountType, v.CurrentBalance, v.Status)
	case *finrbankmodel.AccountPlan:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.account_plan", v.Mnemonic, v.PlanName, v.AccountType)
	case *finrbankmodel.BankRateSheet:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.bank_rate_sheet", v.RateScope, v.CustomerTier)
	case *finrbankmodel.TransactionLedger:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.transaction", v.TxnType, v.TxnCategory, v.Amount)
	case *coremodel.ServiceRequest:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.service_request", v.RequestNumber, v.Title, v.Priority)
	default:
		shared.LogInfoMsg(ctx, MODULE_NAME, "hook.before_execute_generic", req.Method, req.Path, fmt.Sprintf("%T", payload))
	}
	return nil
}

func (s *SelvamInterceptor) AfterExecute(ctx context.Context, req *shared.Request, segments []shared.Segment, result any, err shared.Err) {
	if err != nil {
		shared.LogWarningMsg(ctx, MODULE_NAME, "hook.after_execute_failed", req.Method, req.Path, err)
		return
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "hook.after_execute_success", req.Method, req.Path, fmt.Sprintf("%T", result))
}

// SelvamServiceRequestHook enforces tenant-specific lifecycle policies on ServiceRequest.
type SelvamServiceRequestHook struct {
	shared.BaseTypedEntityHook[coremodel.ServiceRequest]
}

func (h *SelvamServiceRequestHook) BeforeCreate(ctx context.Context, req *coremodel.ServiceRequest) shared.Err {
	if req.Priority == "" {
		req.Priority = "NORMAL"
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "sr.priority_defaulted", req.Title, req.Priority)
	return nil
}

func (h *SelvamServiceRequestHook) BeforeUpdate(ctx context.Context, before *coremodel.ServiceRequest, current *coremodel.ServiceRequest) shared.Err {
	if before != nil && strings.EqualFold(before.Status, "CLOSED") && !strings.EqualFold(current.Status, "CLOSED") {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.sr_closed_reopen"))
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "sr.status_transition", current.Id, before.Status, current.Status)
	return nil
}

// SelvamAccountHook enforces retail banking lifecycle policies on Accounts.
type SelvamAccountHook struct {
	shared.BaseTypedEntityHook[finrbankmodel.Account]
}

func (h *SelvamAccountHook) BeforeCreate(ctx context.Context, acct *finrbankmodel.Account) shared.Err {
	if acct.CurrentBalance < 0 {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.account_negative_balance"))
	}
	if acct.Status == "" {
		acct.Status = "ACTIVE"
	}
	if acct.Currency == "" {
		acct.Currency = "USD"
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "account.created", acct.AccountNumber, acct.AccountType, acct.CurrentBalance, acct.Status)
	return nil
}

func (h *SelvamAccountHook) BeforeUpdate(ctx context.Context, before *finrbankmodel.Account, current *finrbankmodel.Account) shared.Err {
	if before != nil && strings.EqualFold(before.Status, "CLOSED") && !strings.EqualFold(current.Status, "CLOSED") {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.account_closed_reopen"))
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "account.status_update", current.Id, before.Status, current.Status)
	return nil
}

// SelvamTransactionLedgerHook validates immutable ledger postings.
type SelvamTransactionLedgerHook struct {
	shared.BaseTypedEntityHook[finrbankmodel.TransactionLedger]
}

func (h *SelvamTransactionLedgerHook) BeforeCreate(ctx context.Context, txn *finrbankmodel.TransactionLedger) shared.Err {
	if txn.Amount <= 0 {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.txn_non_positive_amount"))
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "txn.created", txn.TxnType, txn.TxnCategory, txn.Amount)
	return nil
}

func init() {
	_ = shared.RegisterTenantResourceFS(TENANT_MNEMONIC, MODULE_NAME, tenantResources)
	shared.RegisterTenantInterceptor(TENANT_MNEMONIC, &SelvamInterceptor{})
	shared.RegisterTenantTypedEntityHook[coremodel.ServiceRequest](TENANT_MNEMONIC, &SelvamServiceRequestHook{})
	shared.RegisterTenantTypedEntityHook[finrbankmodel.Account](TENANT_MNEMONIC, &SelvamAccountHook{})
	shared.RegisterTenantTypedEntityHook[finrbankmodel.TransactionLedger](TENANT_MNEMONIC, &SelvamTransactionLedgerHook{})
}

func main() {
	shared.ServeTenantHooks()
}
