package main

import (
	"context"
	"embed"
	"fmt"
	"strings"
	"valluvapp/dmodels/coremodel"
	"valluvapp/dmodels/hcprovidermodel"
	"valluvapp/shared"
)

const (
	TENANT_MNEMONIC = "nalam"
	MODULE_NAME     = TENANT_MNEMONIC
)

//go:embed resources/*
var tenantResources embed.FS

// NalamInterceptor implements the tenant-specific hook process for the "nalam"
// healthcare provider tenant (<vapps_dir>/nalam/nalam.exe). It compiles strictly
// against valluvapp/shared and valluvapp/dmodels and streams structured logs
// back to the parent vapps.exe process over IPC.
type NalamInterceptor struct {
	shared.BaseInterceptor
}

func (n *NalamInterceptor) BeforeParse(ctx context.Context, req *shared.Request) shared.Err {
	userId, _ := shared.GetUserId(ctx)
	shared.LogInfoMsg(ctx, MODULE_NAME, "hook.before_parse", TENANT_MNEMONIC, userId, req.Method, req.Path)
	return nil
}

func (n *NalamInterceptor) AfterParse(ctx context.Context, req *shared.Request, segments []shared.Segment) shared.Err {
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

func (n *NalamInterceptor) BeforeExecute(ctx context.Context, req *shared.Request, segments []shared.Segment, payload any) shared.Err {
	if payload == nil {
		shared.LogInfoMsg(ctx, MODULE_NAME, "hook.before_execute_empty", req.Method, req.Path)
		return nil
	}

	switch v := payload.(type) {
	case *hcprovidermodel.Patient:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.patient", v.MRN, v.FirstName, v.LastName)
	case *hcprovidermodel.Staff:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.staff", v.StaffNumber, v.Role, v.FirstName, v.LastName)
	case *hcprovidermodel.ServiceItem:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.service_item", v.ServiceCode, v.ServiceName, v.ServiceCategory)
	case *hcprovidermodel.TreatmentPackage:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.treatment_package", v.PackageCode, v.PackageName, v.CareSetting)
	case *hcprovidermodel.Visit:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.visit", v.VisitNumber, v.Setting, v.Status)
	case *hcprovidermodel.Admission:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.admission", v.AdmissionNumber, v.AdmissionType, v.WardClass, v.Status)
	case *hcprovidermodel.EncounterCharge:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.encounter_charge", v.GrossAmount, v.BillableStatus)
	case *coremodel.ServiceRequest:
		shared.LogInfoMsg(ctx, MODULE_NAME, "inspect.service_request", v.RequestNumber, v.Title, v.Priority)
	default:
		shared.LogInfoMsg(ctx, MODULE_NAME, "hook.before_execute_generic", req.Method, req.Path, fmt.Sprintf("%T", payload))
	}
	return nil
}

func (n *NalamInterceptor) AfterExecute(ctx context.Context, req *shared.Request, segments []shared.Segment, result any, err shared.Err) {
	if err != nil {
		shared.LogWarningMsg(ctx, MODULE_NAME, "hook.after_execute_failed", req.Method, req.Path, err)
		return
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "hook.after_execute_success", req.Method, req.Path, fmt.Sprintf("%T", result))
}

// NalamServiceRequestHook enforces tenant-specific lifecycle policies on ServiceRequest.
type NalamServiceRequestHook struct {
	shared.BaseTypedEntityHook[coremodel.ServiceRequest]
}

func (h *NalamServiceRequestHook) BeforeCreate(ctx context.Context, req *coremodel.ServiceRequest) shared.Err {
	if req.Priority == "" {
		req.Priority = "NORMAL"
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "sr.priority_defaulted", req.Title, req.Priority)
	return nil
}

func (h *NalamServiceRequestHook) BeforeUpdate(ctx context.Context, before *coremodel.ServiceRequest, current *coremodel.ServiceRequest) shared.Err {
	if before != nil && strings.EqualFold(before.Status, "CLOSED") && !strings.EqualFold(current.Status, "CLOSED") {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.sr_closed_reopen"))
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "sr.status_transition", current.Id, before.Status, current.Status)
	return nil
}

// NalamAdmissionHook enforces hospital admission lifecycle rules.
type NalamAdmissionHook struct {
	shared.BaseTypedEntityHook[hcprovidermodel.Admission]
}

func (h *NalamAdmissionHook) BeforeCreate(ctx context.Context, adm *hcprovidermodel.Admission) shared.Err {
	if adm.Status == "" {
		adm.Status = "ADMITTED"
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "admission.created", adm.AdmissionNumber, adm.WardClass, adm.Status)
	return nil
}

func (h *NalamAdmissionHook) BeforeUpdate(ctx context.Context, before *hcprovidermodel.Admission, current *hcprovidermodel.Admission) shared.Err {
	if before != nil && strings.EqualFold(before.Status, "DISCHARGED") && !strings.EqualFold(current.Status, "DISCHARGED") {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.admission_discharged_reopen"))
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "admission.status_update", current.Id, before.Status, current.Status)
	return nil
}

// NalamEncounterChargeHook enforces clinical billing integrity rules.
type NalamEncounterChargeHook struct {
	shared.BaseTypedEntityHook[hcprovidermodel.EncounterCharge]
}

func (h *NalamEncounterChargeHook) BeforeCreate(ctx context.Context, chg *hcprovidermodel.EncounterCharge) shared.Err {
	if chg.GrossAmount < 0 || chg.UnitPrice < 0 {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.charge_negative_amount"))
	}
	if chg.BillableStatus == "" {
		chg.BillableStatus = "BILLABLE"
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "charge.created", chg.GrossAmount, chg.BillableStatus)
	return nil
}

func (h *NalamEncounterChargeHook) BeforeUpdate(ctx context.Context, before *hcprovidermodel.EncounterCharge, current *hcprovidermodel.EncounterCharge) shared.Err {
	if before != nil && strings.EqualFold(before.BillableStatus, "SETTLED") && strings.EqualFold(current.BillableStatus, "UNBILLED") {
		return shared.AsErr(shared.ErrUser, shared.FormatMessage(ctx, MODULE_NAME, "err.charge_settled_revert"))
	}
	shared.LogInfoMsg(ctx, MODULE_NAME, "charge.status_update", current.Id, before.BillableStatus, current.BillableStatus)
	return nil
}

func init() {
	_ = shared.RegisterTenantResourceFS(TENANT_MNEMONIC, MODULE_NAME, tenantResources)
	shared.RegisterTenantInterceptor(TENANT_MNEMONIC, &NalamInterceptor{})
	shared.RegisterTenantTypedEntityHook[coremodel.ServiceRequest](TENANT_MNEMONIC, &NalamServiceRequestHook{})
	shared.RegisterTenantTypedEntityHook[hcprovidermodel.Admission](TENANT_MNEMONIC, &NalamAdmissionHook{})
	shared.RegisterTenantTypedEntityHook[hcprovidermodel.EncounterCharge](TENANT_MNEMONIC, &NalamEncounterChargeHook{})
}

func main() {
	shared.ServeTenantHooks()
}
