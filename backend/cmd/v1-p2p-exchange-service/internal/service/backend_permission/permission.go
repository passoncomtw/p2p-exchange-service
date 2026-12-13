// Package backend_permission 定義後台角色、模組與靜態權限表。
//
// 權限表以營運後台 frontend/service-console/src/screens/AdminListScreen/roles.js 為準，
// 兩邊必須同步修改。手動入金（ModuleManualDeposit）、強制下架掛單（ModuleListingForceCancel）
// 與強制取消訂單（ModuleOrderForceCancel）為後端獨立權限，前端表不列；強制取消訂單給超級管理員與客服，
// 其餘只給超級管理員。
package backend_permission

// Role 後台管理員角色。
type Role string

const (
	RoleSuper   Role = "super"
	RoleCS      Role = "cs"
	RoleFinance Role = "finance"
)

// Roles 依顯示順序列出全部角色。
var Roles = []Role{RoleSuper, RoleCS, RoleFinance}

// Module 權限控管的功能模組。
type Module string

const (
	ModuleDashboard     Module = "dashboard"
	ModuleOrders        Module = "orders"
	ModuleListings      Module = "listings"
	ModuleWallet        Module = "wallet"
	ModuleMerchants     Module = "merchants"
	ModuleMembers       Module = "members"
	ModuleKYC           Module = "kyc"
	ModuleLedger        Module = "ledger"
	ModuleAdmins        Module = "admins"
	ModuleSettings      Module = "settings"
	ModuleManualDeposit Module = "manual_deposit"
	// ModuleListingForceCancel 營運強制下架掛單（獨立權限，只給超級管理員）。
	ModuleListingForceCancel Module = "listing_force_cancel"
	// ModuleOrderForceCancel 營運強制取消待付款訂單（獨立權限，給超級管理員與客服）。
	ModuleOrderForceCancel Module = "order_force_cancel"
	// ModuleAudit 稽核紀錄（唯讀，只給超級管理員檢視）。
	ModuleAudit Module = "audit"
	// ModuleFundCollection 資金歸集（觸發、查詢；獨立權限，只給超級管理員）。
	ModuleFundCollection Module = "fund_collection"
)

// Level 權限等級；數值越大權限越高。
type Level int

const (
	LevelNone Level = iota
	LevelView
	LevelFull
)

var rolePermissions = map[Role]map[Module]Level{
	RoleSuper: {
		ModuleDashboard:          LevelFull,
		ModuleOrders:             LevelFull,
		ModuleListings:           LevelFull,
		ModuleWallet:             LevelFull,
		ModuleMerchants:          LevelFull,
		ModuleMembers:            LevelFull,
		ModuleKYC:                LevelFull,
		ModuleLedger:             LevelFull,
		ModuleAdmins:             LevelFull,
		ModuleSettings:           LevelFull,
		ModuleManualDeposit:      LevelFull,
		ModuleListingForceCancel: LevelFull,
		ModuleOrderForceCancel:   LevelFull,
		ModuleAudit:              LevelView,
		ModuleFundCollection:     LevelFull,
	},
	RoleCS: {
		ModuleDashboard:        LevelView,
		ModuleOrders:           LevelFull,
		ModuleMembers:          LevelFull,
		ModuleKYC:              LevelFull,
		ModuleOrderForceCancel: LevelFull,
	},
	RoleFinance: {
		ModuleDashboard: LevelView,
		ModuleWallet:    LevelFull,
		ModuleLedger:    LevelView,
	},
}

// IsValidRole 是否為系統定義的角色。
func IsValidRole(role string) bool {
	_, ok := rolePermissions[Role(role)]
	return ok
}

// LevelOf 回傳角色對模組的權限等級；未知角色或未列出的模組為 LevelNone。
func LevelOf(role Role, module Module) Level {
	return rolePermissions[role][module]
}

// Requirement 單一路由要求的權限。零值代表「未宣告」，授權中介層一律拒絕。
type Requirement struct {
	module   Module
	level    Level
	selfOnly bool
}

// Require 要求角色對 module 至少具備 level 等級。
func Require(module Module, level Level) Requirement {
	return Requirement{module: module, level: level}
}

// RequireSelf 任何有效的已登入管理員皆可呼叫（含須改密碼者），只能存取自己的資料。
func RequireSelf() Requirement {
	return Requirement{selfOnly: true}
}

// Declared 是否已宣告權限。
func (r Requirement) Declared() bool {
	return r.selfOnly || (r.module != "" && r.level > LevelNone)
}

// AllowsPendingPasswordChange 須改密碼的帳號是否可呼叫此路由。
func (r Requirement) AllowsPendingPasswordChange() bool {
	return r.selfOnly
}

// Allows 角色是否滿足此權限要求；未宣告的要求一律不允許。
func (r Requirement) Allows(role Role) bool {
	if !r.Declared() {
		return false
	}
	if _, known := rolePermissions[role]; !known {
		return false
	}
	if r.selfOnly {
		return true
	}
	return LevelOf(role, r.module) >= r.level
}
