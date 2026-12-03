package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/marcelorodrigo/freshguard/internal/pagination"
	"github.com/marcelorodrigo/freshguard/internal/store"
)

// Admin rules ported from the Laravel UserPolicy: only an administrator may
// list, create, update or delete accounts; nobody deletes themselves; the
// last administrator survives; an administrator cannot take their own rights
// away.

// UserPage is one page of accounts and the links to its neighbours.
type UserPage struct {
	Users []User
	// Q is the filter the page answers, trimmed.
	Q string
	pagination.Page
}

// AdminUserPatch is the payload of PATCH /api/v1/users/{id}. A nil field is
// left alone.
type AdminUserPatch struct {
	Name     *string
	Email    *string
	IsAdmin  *bool
	Password *string
}

// userSortable is the sort surface of GET /api/v1/users.
func userSortable() pagination.Sortable {
	return pagination.Sortable{
		Fields: []pagination.Field{
			{Name: "name", Expr: "name"},
			{Name: "email", Expr: "email"},
			{Name: "is_admin", Expr: "is_admin", Integer: true},
			{Name: "created_at", Expr: "created_at"},
		},
		Default: "+name",
		ID:      pagination.Field{Name: "id", Expr: "id"},
	}
}

// userKey renders one account's value for a sort field.
func userKey(field string, user User) pagination.Value {
	switch field {
	case "email":
		return pagination.Text(user.Email)
	case "is_admin":
		return pagination.Bool(user.IsAdmin)
	case "created_at":
		return pagination.Text(formatTime(user.CreatedAt))
	default:
		return pagination.Text(user.Name)
	}
}

// userKeys renders the sort-key values of one row of a page, id last.
func userKeys(spec []pagination.Key, users []User, index int) []pagination.Value {
	if index < 0 || index >= len(users) {
		return nil
	}

	values := make([]pagination.Value, 0, len(spec)+1)
	for _, key := range spec {
		values = append(values, userKey(key.Field.Name, users[index]))
	}

	return append(values, pagination.Text(users[index].ID))
}

// ListUsers returns one page of accounts, optionally filtered by a name or
// email fragment.
func (s *Service) ListUsers(ctx context.Context, query pagination.Query) (UserPage, error) {
	request, err := query.Parse(userSortable())
	if err != nil {
		return UserPage{}, err
	}

	users, span, err := s.userPage(ctx, request)
	if err != nil {
		return UserPage{}, err
	}

	final, err := s.userTail(ctx, request, span)
	if err != nil {
		return UserPage{}, err
	}

	return UserPage{
		Users: users,
		Q:     request.Filter,
		Page: span.Page(request,
			userKeys(request.Sort, users, 0),
			userKeys(request.Sort, users, len(users)-1),
			final),
	}, nil
}

// userPage reads one page of accounts in the direction the request travels.
func (s *Service) userPage(ctx context.Context, request pagination.Request) ([]User, pagination.Span, error) {
	where, filterArgs := userFilter(request.Filter)
	predicate, predicateArgs := pagination.Where(request.Cursor, userSortable().ID)

	statement := selectUsers + " FROM users " + where
	if predicate != "" {
		if where == "" {
			statement += " WHERE "
		} else {
			statement += " AND "
		}
		statement += predicate
	}
	statement += " ORDER BY " +
		pagination.Order(request.Sort, userSortable().ID, request.Backward()) + " LIMIT ?"

	// One row beyond the page tells the page whether another one follows.
	args := slices.Concat(filterArgs, predicateArgs, []any{request.Limit + 1})
	users, err := s.readUsers(ctx, statement, args)
	if err != nil {
		return nil, pagination.Span{}, err
	}

	span := pagination.Span{
		Limit:    request.Limit,
		Rows:     len(users),
		Resumed:  request.Resumed(),
		Backward: request.Backward(),
	}

	return pagination.Cut(users, span), span, nil
}

// userTail reads the collection from its end to find where its final page
// starts, which is what the `last` link points at.
func (s *Service) userTail(ctx context.Context, request pagination.Request, span pagination.Span) ([]pagination.Value, error) {
	if !span.More() {
		return nil, nil
	}

	where, filterArgs := userFilter(request.Filter)
	statement := selectUsers + " FROM users " + where + " ORDER BY " +
		pagination.Order(request.Sort, userSortable().ID, true) + " LIMIT ?"

	users, err := s.readUsers(ctx, statement, slices.Concat(filterArgs, []any{request.Limit + 1}))
	if err != nil {
		return nil, err
	}

	// The cursor resumes after the row it names, so the final page starts one
	// row past the one named here.
	return userKeys(request.Sort, users, request.Limit), nil
}

// readUsers runs one page query and scans its rows in order.
func (s *Service) readUsers(ctx context.Context, statement string, args []any) ([]User, error) {
	rows, err := s.db.Reader().QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer func() { _ = rows.Close() }()

	users := []User{}
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read users: %w", err)
	}

	return users, nil
}

func userFilter(term string) (string, []any) {
	term = strings.TrimSpace(term)
	if term == "" {
		return "", nil
	}

	pattern := "%" + escapeLike(strings.ToLower(term)) + "%"
	where := `WHERE (
		LOWER(name) LIKE ? ESCAPE '\'
		OR LOWER(email) LIKE ? ESCAPE '\'
	)`

	return where, []any{pattern, pattern}
}

// escapeLike makes %, _ and \ literal in a LIKE pattern.
func escapeLike(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

// AdminUpdateUser applies an administrator's patch to one account. Setting a
// password on somebody else is a temporary password: it signs them out and
// forces a change on the next sign-in. Setting your own password is an ordinary
// change and keeps you signed in.
func (s *Service) AdminUpdateUser(ctx context.Context, actorID, targetID string, patch AdminUserPatch) (User, error) {
	newHash := ""
	if patch.Password != nil {
		if err := ValidatePassword(*patch.Password); err != nil {
			return User{}, err
		}
		var err error
		if newHash, err = HashPassword(*patch.Password); err != nil {
			return User{}, err
		}
	}

	tx, err := s.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return User{}, fmt.Errorf("begin admin update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := adminActor(ctx, tx, actorID); err != nil {
		return User{}, err
	}

	user, hash, err := adminTarget(ctx, tx, targetID)
	if err != nil {
		return User{}, err
	}
	update := adminUpdate{
		tx:       tx,
		user:     &user,
		hash:     hash,
		newHash:  newHash,
		now:      s.now().UTC(),
		actorID:  actorID,
		targetID: targetID,
		patch:    patch,
	}
	if err := applyAdminUpdate(ctx, update); err != nil {
		return User{}, err
	}

	if err := tx.Commit(); err != nil {
		return User{}, fmt.Errorf("commit admin update: %w", err)
	}

	return s.userByID(ctx, targetID)
}

func adminTarget(ctx context.Context, tx *sql.Tx, targetID string) (User, string, error) {
	user, hash, err := userByIDWithHash(ctx, tx, targetID)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, "", ErrUserNotFound
	}
	if err != nil {
		return User{}, "", fmt.Errorf("read user %s: %w", targetID, err)
	}
	return user, hash, nil
}

// adminUpdate is one administrator's patch in flight: the open transaction,
// the target row it read, both password hashes and the actor's clock.
// Grouping them keeps the rule's parameter count readable.
type adminUpdate struct {
	tx       *sql.Tx
	user     *User
	hash     string
	newHash  string
	now      time.Time
	actorID  string
	targetID string
	patch    AdminUserPatch
}

// applyAdminUpdate writes the validated patch. The caller hashed a new password
// before opening the transaction, so argon2 work never holds the writer.
func applyAdminUpdate(ctx context.Context, update adminUpdate) error {
	if err := applyAdminFields(update.user, update.targetID, update.actorID, update.patch); err != nil {
		return err
	}
	if update.patch.Password != nil {
		update.hash = update.newHash
		// A password chosen by somebody else is temporary; your own is not.
		update.user.MustReset = update.targetID != update.actorID
	}

	update.user.UpdatedAt = update.now
	if err := updateAdminUser(ctx, update.tx, *update.user, update.hash); err != nil {
		return err
	}

	if update.patch.Password == nil || update.targetID == update.actorID {
		return nil
	}
	return revokeUserSessions(ctx, update.tx, update.targetID)
}

// adminActor reads the account performing an admin operation and refuses a
// caller without the administrator flag.
func adminActor(ctx context.Context, tx *sql.Tx, actorID string) error {
	actor, _, err := userByIDWithHash(ctx, tx, actorID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return fmt.Errorf("read acting user %s: %w", actorID, err)
	}
	if !actor.IsAdmin {
		return ErrForbidden
	}
	return nil
}

// applyAdminFields validates and writes the fields of an admin patch.
func applyAdminFields(user *User, targetID, actorID string, patch AdminUserPatch) error {
	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		if err := ValidateName(name); err != nil {
			return err
		}
		user.Name = name
	}
	if patch.Email != nil {
		email := strings.TrimSpace(*patch.Email)
		if err := ValidateEmail(email); err != nil {
			return err
		}
		user.Email = email
	}
	if patch.IsAdmin == nil {
		return nil
	}
	if targetID == actorID && !*patch.IsAdmin {
		return ErrCannotDemoteSelf
	}
	user.IsAdmin = *patch.IsAdmin
	return nil
}

func updateAdminUser(ctx context.Context, tx *sql.Tx, user User, hash string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE users
		SET name = ?, email = ?, password_hash = ?, is_admin = ?, must_reset = ?, updated_at = ?
		WHERE id = ?`,
		user.Name, user.Email, hash, user.IsAdmin, user.MustReset,
		formatTime(user.UpdatedAt), user.ID); err != nil {
		if store.IsUniqueViolation(err) {
			return fieldError("email", "unique")
		}
		return fmt.Errorf("update user %s: %w", user.ID, err)
	}
	return nil
}

func revokeUserSessions(ctx context.Context, tx *sql.Tx, userID string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", userID); err != nil {
		return fmt.Errorf("revoke sessions for %s: %w", userID, err)
	}
	return nil
}

// DeleteUser removes an account. It refuses to leave the household without an
// administrator and refuses a self-delete; because the actor is an
// administrator, those two rules cover every row that could strand the
// household.
func (s *Service) DeleteUser(ctx context.Context, actorID, targetID string) error {
	tx, err := s.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete user: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := adminActor(ctx, tx, actorID); err != nil {
		return err
	}

	target, _, err := userByIDWithHash(ctx, tx, targetID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return fmt.Errorf("read user %s: %w", targetID, err)
	}

	if target.IsAdmin {
		var admins int
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM users WHERE is_admin = 1").Scan(&admins); err != nil {
			return fmt.Errorf("count admins: %w", err)
		}
		if admins <= 1 {
			return ErrLastAdmin
		}
	}
	if targetID == actorID {
		return ErrCannotDeleteSelf
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM users WHERE id = ?", targetID); err != nil {
		return fmt.Errorf("delete user %s: %w", targetID, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete user: %w", err)
	}
	return nil
}

// queryRower is the part of *sql.DB and *sql.Tx the admin rules read through.
type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// userByIDWithHash reads an account and its password hash. The admin rules need
// the flag and the update needs the hash, so they share one read.
func userByIDWithHash(ctx context.Context, q queryRower, userID string) (User, string, error) {
	var hash string
	user, err := scanUser(q.QueryRowContext(ctx,
		selectUsers+", password_hash FROM users WHERE id = ?", userID), &hash)
	if err != nil {
		return User{}, "", err
	}
	return user, hash, nil
}
