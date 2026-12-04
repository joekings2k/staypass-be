package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/joekings2k/staypass-be/internal/platform/hash"
	"github.com/joekings2k/staypass-be/internal/user"
	"github.com/stretchr/testify/require"
)

// fakeUserRepo returns a fixed user or error for every lookup, so each test
// case can put Login on exactly one failure path.
type fakeUserRepo struct {
	user *user.User
	err  error
}

func (r *fakeUserRepo) lookup() (*user.User, error) { return r.user, r.err }

func (r *fakeUserRepo) GetUserByID(context.Context, uuid.UUID) (*user.User, error) {
	return r.lookup()
}
func (r *fakeUserRepo) GetUserByEmail(context.Context, string) (*user.User, error) {
	return r.lookup()
}
func (r *fakeUserRepo) GetUserByPhone(context.Context, string) (*user.User, error) {
	return r.lookup()
}
func (r *fakeUserRepo) CreateUser(context.Context, user.CreateUserParams) (*user.User, error) {
	return nil, errors.New("not used")
}
func (r *fakeUserRepo) SetPasswordHash(context.Context, uuid.UUID, string) (*user.User, error) {
	return nil, errors.New("not used")
}

func doLogin(t *testing.T, repo *fakeUserRepo, body string) *httptest.ResponseRecorder {
	t.Helper()
	svc := &AuthService{userRepo: repo, hasher: hash.NewBcryptHasher()}
	h := NewHandlerService(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Login(rec, req)
	return rec
}

// TestLogin_FailuresAreIndistinguishable covers roadmap item A5 (ISS-03, T-08).
// A caller must not be able to tell from the response whether an account
// exists, has a password set, or was given the wrong password.
func TestLogin_FailuresAreIndistinguishable(t *testing.T) {
	hashed, err := hash.NewBcryptHasher().Hash("correct-password")
	require.NoError(t, err)

	claimed := &user.User{ID: uuid.New(), Phone: "08010000000", PasswordHash: &hashed}
	unclaimed := &user.User{ID: uuid.New(), Phone: "08020000000", PasswordHash: nil}

	cases := []struct {
		name string
		repo *fakeUserRepo
		body string
	}{
		{"unknown account by phone", &fakeUserRepo{err: user.ErrUserNotFound}, `{"identifier":"08099999999","password":"whatever-123"}`},
		{"unknown account by email", &fakeUserRepo{err: user.ErrUserNotFound}, `{"identifier":"nobody@example.com","password":"whatever-123"}`},
		{"wrong password", &fakeUserRepo{user: claimed}, `{"identifier":"08010000000","password":"wrong-password"}`},
		{"unclaimed account (no password set)", &fakeUserRepo{user: unclaimed}, `{"identifier":"08020000000","password":"whatever-123"}`},
		// T-08: a password shorter than the registration minimum must still be
		// checked, not rejected by validation with a different response.
		{"short wrong password", &fakeUserRepo{user: claimed}, `{"identifier":"08010000000","password":"abc"}`},
	}

	var wantBody string
	for i, tc := range cases {
		rec := doLogin(t, tc.repo, tc.body)

		require.Equal(t, http.StatusUnauthorized, rec.Code, "%s: status", tc.name)
		require.NotContains(t, rec.Header(), "Set-Cookie", "%s: no session cookie", tc.name)

		if i == 0 {
			wantBody = rec.Body.String()
			require.Contains(t, wantBody, "invalid credentials")
			continue
		}
		require.Equal(t, wantBody, rec.Body.String(), "%s: body differs from %q", tc.name, cases[0].name)
	}
}

// TestLogin_LookupFailureIsServerError covers the other half of ISS-03: a
// database failure during lookup is our fault, not the caller's, so it must be
// a 500 and must not be disguised as "invalid credentials".
func TestLogin_LookupFailureIsServerError(t *testing.T) {
	repo := &fakeUserRepo{err: errors.New("connection refused")}
	rec := doLogin(t, repo, `{"identifier":"08010000000","password":"whatever-123"}`)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.NotContains(t, rec.Body.String(), "invalid credentials")
	require.NotContains(t, rec.Body.String(), "connection refused", "internal error detail must not leak")
}

// TestLogin_EmptyPasswordStillValidated keeps the one validation login does
// need: the field must be present.
func TestLogin_EmptyPasswordStillValidated(t *testing.T) {
	rec := doLogin(t, &fakeUserRepo{}, `{"identifier":"08010000000","password":""}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}
