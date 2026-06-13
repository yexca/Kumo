package rbac

type Role string

const (
	SuperAdmin Role = "super_admin"
	Admin      Role = "admin"
	Uploader   Role = "uploader"
	ReadOnly   Role = "readonly"
	Disabled   Role = "disabled"
)

const (
	AuthLogin             = "auth.login"
	ImagesUpload          = "images.upload"
	ImagesViewOwn         = "images.view_own"
	ImagesDeleteOwn       = "images.delete_own"
	ImagesManageAll       = "images.manage_all"
	UsersCreate           = "users.create"
	UsersUpdate           = "users.update"
	UsersManageSuperAdmin = "users.manage_super_admin"
	SettingsManage        = "settings.manage"
	BlocklistsManage      = "blocklists.manage"
	DomainsManage         = "domains.manage"
	TokensManageSelf      = "tokens.manage_self"
	LogsView              = "logs.view"
	AuditView             = "audit.view"
)

func Permissions(role string) []string {
	switch Role(role) {
	case SuperAdmin:
		return []string{
			AuthLogin,
			ImagesUpload,
			ImagesViewOwn,
			ImagesDeleteOwn,
			ImagesManageAll,
			UsersCreate,
			UsersUpdate,
			UsersManageSuperAdmin,
			SettingsManage,
			BlocklistsManage,
			DomainsManage,
			TokensManageSelf,
			LogsView,
			AuditView,
		}
	case Admin:
		return []string{
			AuthLogin,
			ImagesUpload,
			ImagesViewOwn,
			ImagesDeleteOwn,
			ImagesManageAll,
			UsersCreate,
			UsersUpdate,
			SettingsManage,
			BlocklistsManage,
			DomainsManage,
			TokensManageSelf,
			LogsView,
			AuditView,
		}
	case Uploader:
		return []string{AuthLogin, ImagesUpload, ImagesViewOwn, ImagesDeleteOwn, TokensManageSelf}
	case ReadOnly:
		return []string{AuthLogin, ImagesViewOwn}
	default:
		return nil
	}
}

func HasPermission(role, permission string) bool {
	for _, candidate := range Permissions(role) {
		if candidate == permission {
			return true
		}
	}
	return false
}

func ValidRole(role string) bool {
	switch Role(role) {
	case SuperAdmin, Admin, Uploader, ReadOnly, Disabled:
		return true
	default:
		return false
	}
}

func ValidStatus(status string) bool {
	return status == "active" || status == "disabled"
}
