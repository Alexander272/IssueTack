package pq_models

import (
	"database/sql"
	"time"
)

type User struct {
	Id                     string         `db:"id"`
	Username               string         `db:"username"`
	Email                  string         `db:"email"`
	FirstName              string         `db:"first_name"`
	LastName               string         `db:"last_name"`
	CreatedAt              time.Time      `db:"created_at"`
	MattermostID           sql.NullString `db:"mattermost_id"`
	SiteId                 sql.NullString `db:"user_site_id"`
	DepartmentId           sql.NullString `db:"user_department_id"`
	DepartmentName         sql.NullString `db:"department_name"`
	DepartmentAbbreviation sql.NullString `db:"department_abbreviation"`
	UserIsActive           sql.NullBool   `db:"user_is_active"`
	UserIsSystem           sql.NullBool   `db:"user_is_system"`
	UserSource             sql.NullString `db:"user_source"`
	UserRealmId            sql.NullString `db:"ur_id"`
	IsActive               sql.NullBool   `db:"is_active"`
	RoleId                 sql.NullString `db:"role_id"`
	RoleSlug               sql.NullString `db:"role_slug"`
	RoleName               sql.NullString `db:"role_name"`
	RoleDescription        sql.NullString `db:"role_description"`
	RoleLevel              sql.NullInt64  `db:"role_level"`
	RoleIsActive           sql.NullBool   `db:"role_is_active"`
	RoleIsEditable         sql.NullBool   `db:"role_is_editable"`
	RealmId                sql.NullString `db:"realm_id"`
	RealmName              sql.NullString `db:"realm_name"`
	RealmDescription       sql.NullString `db:"realm_description"`
	RealmIsActive          sql.NullBool   `db:"realm_is_active"`
	RealmCreatedAt         sql.NullTime   `db:"realm_created_at"`
	InternalNumber         sql.NullString `db:"internal_number"`
}
