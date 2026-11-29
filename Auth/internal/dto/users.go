package dto

type CreateUserDTO struct {
	Email        string
	PasswordHash []byte
	FirstName    string
	LastName     string
	IsSuperUser  bool
}

type UpdateUserDTO struct {
	ID        string  `validate:"required,uuid"`
	FirstName *string `validate:"omitempty,min=1,max=100"`
	LastName  *string `validate:"omitempty,min=1,max=100"`
}
