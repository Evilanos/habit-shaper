package service

import (
	"context"
	"errors"
	"time"

	"github.com/habitshaper/api/internal/domain"
)

type RegisterInput struct {
	Email       string
	Password    string
	DisplayName *string
}

type LoginInput struct {
	Email    string
	Password string
}

type AuthResult struct {
	Token     string
	ExpiresAt time.Time
	User      domain.User
}

type UpdateProfileInput struct {
	DisplayName *string
}

type ChangePasswordInput struct {
	CurrentPassword string
	NewPassword     string
}

// AuthService covers registration, sign-in and the caller's own account.
type AuthService struct {
	users  UserRepository
	hasher PasswordHasher
	tokens TokenIssuer
}

func NewAuthService(users UserRepository, hasher PasswordHasher, tokens TokenIssuer) *AuthService {
	return &AuthService{users: users, hasher: hasher, tokens: tokens}
}

// invalidCredentials is returned for an unknown email and a wrong password
// alike, so the response never reveals which accounts exist.
var invalidCredentials = domain.NewUnauthorized("Email or password is incorrect")

func (s *AuthService) Register(ctx context.Context, in RegisterInput) (AuthResult, error) {
	errs := fieldErrors{}
	email := normalizeEmail(in.Email, errs)
	checkPassword("password", in.Password, errs)
	name := optionalText("displayName", in.DisplayName, maxDisplayName, errs)
	if err := errs.err(); err != nil {
		return AuthResult{}, err
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return AuthResult{}, err
	}
	user, err := s.users.Create(ctx, email, hash, name)
	if errors.Is(err, domain.ErrDuplicate) {
		return AuthResult{}, domain.NewConflict("An account with this email already exists",
			map[string]string{"email": "This email is already registered"})
	}
	if err != nil {
		return AuthResult{}, err
	}
	return s.issue(user)
}

func (s *AuthService) Login(ctx context.Context, in LoginInput) (AuthResult, error) {
	errs := fieldErrors{}
	email := normalizeEmail(in.Email, errs)
	if in.Password == "" {
		errs.add("password", "Password is required")
	}
	if err := errs.err(); err != nil {
		return AuthResult{}, err
	}

	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) {
		// Hash anyway so an unknown email costs as long as a wrong password and
		// response timing does not reveal which accounts exist.
		_, _ = s.hasher.Hash(in.Password)
		return AuthResult{}, invalidCredentials
	}
	if err != nil {
		return AuthResult{}, err
	}
	if !s.hasher.Compare(user.PasswordHash, in.Password) {
		return AuthResult{}, invalidCredentials
	}
	return s.issue(user)
}

func (s *AuthService) Me(ctx context.Context, userID int64) (domain.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		// A valid token for a deleted account is a dead session, not a 404.
		return domain.User{}, domain.NewUnauthorized("Your session has ended, please sign in again")
	}
	return user, err
}

func (s *AuthService) UpdateProfile(ctx context.Context, userID int64, in UpdateProfileInput) (domain.User, error) {
	errs := fieldErrors{}
	name := optionalText("displayName", in.DisplayName, maxDisplayName, errs)
	if err := errs.err(); err != nil {
		return domain.User{}, err
	}
	return s.users.UpdateDisplayName(ctx, userID, name)
}

// ChangePassword revokes every existing session, including ones on a lost or
// shared device, and returns a fresh session so the caller stays signed in.
func (s *AuthService) ChangePassword(ctx context.Context, userID int64, in ChangePasswordInput) (AuthResult, error) {
	errs := fieldErrors{}
	checkPassword("newPassword", in.NewPassword, errs)
	if err := errs.err(); err != nil {
		return AuthResult{}, err
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return AuthResult{}, err
	}
	if !s.hasher.Compare(user.PasswordHash, in.CurrentPassword) {
		return AuthResult{}, domain.NewValidation(map[string]string{"currentPassword": "Current password is incorrect"})
	}
	hash, err := s.hasher.Hash(in.NewPassword)
	if err != nil {
		return AuthResult{}, err
	}
	updated, err := s.users.UpdatePassword(ctx, userID, hash)
	if err != nil {
		return AuthResult{}, err
	}
	return s.issue(updated)
}

type DeviceInput struct {
	Timezone string
	Locale   string
}

// UpdateDevice records the timezone and language the user's device reports,
// so reminders go out at their local time, in their language.
func (s *AuthService) UpdateDevice(ctx context.Context, userID int64, in DeviceInput) (domain.User, error) {
	errs := fieldErrors{}
	// The embedded tz database (time/tzdata) is the source of truth: a zone
	// Go cannot load would also break the scheduler's query.
	if in.Timezone == "" || len(in.Timezone) > 64 {
		errs.add("timezone", "Unknown timezone")
	} else if _, err := time.LoadLocation(in.Timezone); err != nil {
		errs.add("timezone", "Unknown timezone")
	}
	if in.Locale != "en" && in.Locale != "id" {
		errs.add("locale", "Unsupported language")
	}
	if err := errs.err(); err != nil {
		return domain.User{}, err
	}
	return s.users.UpdateDevice(ctx, userID, in.Timezone, in.Locale)
}

// RevokeOtherSessions signs the user out on every device, then hands the
// calling device a fresh session.
func (s *AuthService) RevokeOtherSessions(ctx context.Context, userID int64) (AuthResult, error) {
	updated, err := s.users.RevokeSessions(ctx, userID)
	if err != nil {
		return AuthResult{}, err
	}
	return s.issue(updated)
}

// CheckSession reports whether a token's version is still current. A deleted
// account and a revoked token both end the session.
func (s *AuthService) CheckSession(ctx context.Context, userID int64, version int) error {
	user, err := s.users.FindByID(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && user.TokenVersion != version) {
		return domain.NewUnauthorized("Your session has ended, please sign in again")
	}
	return err
}

// DeleteAccount removes the user and, by cascade, every habit, log and goal.
// The password is asked again because this cannot be undone.
func (s *AuthService) DeleteAccount(ctx context.Context, userID int64, password string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if !s.hasher.Compare(user.PasswordHash, password) {
		return domain.NewValidation(map[string]string{"password": "Password is incorrect"})
	}
	return s.users.Delete(ctx, userID)
}

func (s *AuthService) issue(user domain.User) (AuthResult, error) {
	token, exp, err := s.tokens.Issue(user.ID, user.TokenVersion)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{Token: token, ExpiresAt: exp, User: user}, nil
}
