package repo

import (
	"Classroom/Auth/internal/domain"
	"Classroom/Auth/internal/dto"
	"context"
	"errors"

	"database/sql"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type userRepo struct {
	storage *sqlx.DB
	qb      sq.StatementBuilderType
}

func NewUserRepo(storage *sqlx.DB) *userRepo {
	qb := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	return &userRepo{
		storage: storage,
		qb:      qb,
	}
}

func (r *userRepo) Create(ctx context.Context, dto dto.CreateUserDTO) (domain.User, error) {
	query, args := r.qb.
		Insert("users").
		Columns("email", "password_hash", "is_superuser", "first_name", "last_name").
		Values(dto.Email, dto.PasswordHash, dto.IsSuperUser, dto.FirstName, dto.LastName).
		Suffix("RETURNING *").
		MustSql()

	var user User
	if err := r.storage.GetContext(ctx, &user, query, args...); err != nil {
		if isUniqueViolation(err) {
			return domain.User{}, domain.ErrUserAlreadyExists
		}
		return domain.User{}, err
	}
	return user.ToDomain(), nil
}

func (r *userRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	query, args := r.qb.
		Select("user_id", "email", "password_hash", "is_superuser", "role", "first_name", "last_name").
		From("users").
		Where(sq.Eq{"email": email}).
		MustSql()

	var user User
	err := r.storage.GetContext(ctx, &user, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, domain.ErrUserNotFound
	}
	if err != nil {
		return domain.User{}, err
	}
	return user.ToDomain(), nil
}

func (r *userRepo) GetByID(ctx context.Context, id string) (domain.User, error) {
	query, args := r.qb.
		Select("user_id", "email", "password_hash", "is_superuser", "role", "first_name", "last_name").
		From("users").
		Where(sq.Eq{"user_id": id}).
		MustSql()

	var user User
	err := r.storage.GetContext(ctx, &user, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, domain.ErrUserNotFound
	}
	if err != nil {
		return domain.User{}, err
	}
	return user.ToDomain(), nil
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Code.Name() == "unique_violation"
	}
	return false
}

func (r *userRepo) Update(ctx context.Context, payload dto.UpdateUserDTO) (domain.User, error) {
	m := make(map[string]any)
	if payload.FirstName != nil {
		m["first_name"] = *payload.FirstName
	}
	if payload.LastName != nil {
		m["last_name"] = *payload.LastName
	}
	if len(m) == 0 {
		return r.GetByID(ctx, payload.ID)
	}

	query, args := r.qb.
		Update("users").
		SetMap(m).
		Where(sq.Eq{"user_id": payload.ID}).
		Suffix("RETURNING user_id, email, password_hash, is_superuser, role, first_name, last_name").
		MustSql()

	var user User
	err := r.storage.GetContext(ctx, &user, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, domain.ErrUserNotFound
	}
	if err != nil {
		return domain.User{}, err
	}
	return user.ToDomain(), nil
}
