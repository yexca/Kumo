package rbac

type Role string

const (
	SuperAdmin Role = "super_admin"
	Admin      Role = "admin"
	Uploader   Role = "uploader"
	ReadOnly   Role = "readonly"
	Disabled   Role = "disabled"
)

func Permissions(role string) []string {
	switch Role(role) {
	case SuperAdmin:
		return []string{"login", "upload", "images:own", "images:manage", "users:manage", "settings:manage", "logs:view"}
	case Admin:
		return []string{"login", "upload", "images:own", "images:manage", "users:manage", "settings:manage", "logs:view"}
	case Uploader:
		return []string{"login", "upload", "images:own"}
	case ReadOnly:
		return []string{"login", "images:own"}
	default:
		return nil
	}
}
