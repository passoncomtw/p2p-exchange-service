package backend_permission

import (
	"os"
	"regexp"
	"testing"
)

// frontendRolesFile 營運後台的權限表；後端權限表以它為準。
const frontendRolesFile = "../../../../../../frontend/service-console/src/screens/AdminListScreen/roles.js"

var levelByName = map[string]Level{"full": LevelFull, "view": LevelView, "none": LevelNone}

// TestPermissionTableMatchesFrontend 後端靜態權限表與前端 roles.js 逐格一致（手動入金、強制下架掛單與強制取消訂單為後端獨立權限，前端表不列）。
func TestPermissionTableMatchesFrontend(t *testing.T) {
	src, err := os.ReadFile(frontendRolesFile)
	if err != nil {
		t.Skipf("frontend roles.js not available: %v", err)
	}
	row := regexp.MustCompile(`\['(\w+)',\s*'(\w+)',\s*'(\w+)',\s*'(\w+)'\]`)
	matches := row.FindAllStringSubmatch(string(src), -1)
	if len(matches) == 0 {
		t.Fatal("no permission rows parsed from roles.js")
	}
	seen := map[Module]bool{}
	for _, m := range matches {
		module := Module(m[1])
		seen[module] = true
		for i, role := range Roles {
			want, ok := levelByName[m[i+2]]
			if !ok {
				t.Fatalf("unknown level %q in roles.js", m[i+2])
			}
			if got := LevelOf(role, module); got != want {
				t.Errorf("%s/%s: backend=%d frontend=%d", role, module, got, want)
			}
		}
	}
	for role, modules := range rolePermissions {
		for module := range modules {
			if !backendOnlyModules[module] && !seen[module] {
				t.Errorf("%s/%s exists in backend table but not in roles.js", role, module)
			}
		}
	}
}

// backendOnlyModules 後端獨立權限，前端 roles.js 不列。
var backendOnlyModules = map[Module]bool{
	ModuleManualDeposit:      true,
	ModuleListingForceCancel: true,
	ModuleOrderForceCancel:   true,
}

// TestBackendOnlyModules 強制取消訂單允許超級管理員與客服，其餘後端獨立權限只允許超級管理員。
func TestBackendOnlyModules(t *testing.T) {
	for module := range backendOnlyModules {
		req := Require(module, LevelFull)
		for _, role := range Roles {
			want := role == RoleSuper || (module == ModuleOrderForceCancel && role == RoleCS)
			if got := req.Allows(role); got != want {
				t.Errorf("%s/%s: allows=%v, want %v", module, role, got, want)
			}
		}
	}
}

func TestRequirementDefaults(t *testing.T) {
	if (Requirement{}).Declared() || (Requirement{}).Allows(RoleSuper) {
		t.Fatal("zero requirement must be undeclared and deny everyone")
	}
	if Require(ModuleOrders, LevelNone).Declared() {
		t.Fatal("level none is not a valid declaration")
	}
	if RequireSelf().Allows(Role("admin")) {
		t.Fatal("unknown roles must be denied")
	}
	if !RequireSelf().AllowsPendingPasswordChange() || Require(ModuleAdmins, LevelView).AllowsPendingPasswordChange() {
		t.Fatal("only self routes are reachable before changing password")
	}
}
