package dto

type RegisterDTO struct {
	Email     string `validate:"required,email"`
	Password  string `validate:"required"`
	FirstName string `validate:"required"`
	LastName  string `validate:"required"`
}

type LoginDTO struct {
	Email    string `validate:"required,email"`
	Password string `validate:"required"`
}

type TokensDTO struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int32
	UserID       string
	Email        string
	FirstName    string
	LastName     string
	IsSuperUser  bool
	Role         string
}
