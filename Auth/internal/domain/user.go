package domain

const (
	RoleUser      = "user"
	RoleModerator = "moderator"
	RoleAdmin     = "admin"
	RoleSuperUser = "superuser"
)

type User struct {
	ID           string
	Email        string
	FirstName    string
	LastName     string
	IsSuperUser  bool
	Role         string
	PasswordHash []byte
}
