-- Every query is scoped by estate_id, which comes from the {estate_id} route
-- param that RequireEstate has already validated. A unit id from another
-- estate therefore matches nothing.

-- name: CreateUnit :one
-- Create a new unit.
INSERT INTO units (estate_id, label, block, unit_type, bedrooms, status)
VALUES (@estate_id, @label, @block, @unit_type, @bedrooms, @status)
RETURNING *;

-- name: GetUnitByID :one
-- Get a unit by its ID within an estate.
SELECT * FROM units
WHERE id = @id AND estate_id = @estate_id;

-- name: ListUnits :many
-- List units in an estate, newest first, one page at a time. Pass a NULL
-- status to list every status.
SELECT * FROM units
WHERE estate_id = @estate_id
  AND (sqlc.narg(status)::unit_status IS NULL OR status = sqlc.narg(status))
ORDER BY created_at DESC
LIMIT @page_size OFFSET @page_offset;

-- name: CountUnits :one
-- Count units in an estate with the same filter as ListUnits, so page counts
-- line up.
SELECT count(*) FROM units
WHERE estate_id = @estate_id
  AND (sqlc.narg(status)::unit_status IS NULL OR status = sqlc.narg(status));

-- name: UpdateUnit :one
-- Update a unit's details.
UPDATE units
SET label = @label, block = @block, unit_type = @unit_type, bedrooms = @bedrooms, status = @status
WHERE id = @id AND estate_id = @estate_id
RETURNING *;

-- name: SetUnitStatus :one
-- Set the status of a unit.
UPDATE units
SET status = @status
WHERE id = @id AND estate_id = @estate_id
RETURNING *;

-- name: DeleteUnit :exec
-- Delete a unit. Fails with a foreign-key violation if the unit has any
-- ownership rows (current or past); mark it 'unavailable' instead.
DELETE FROM units
WHERE id = @id AND estate_id = @estate_id;


-- ---- ownership ----

-- name: AddUnitOwner :one
-- Record a user as a current owner of a unit. Fails on uq_unit_owners_current
-- if they already own it, and on uq_unit_owners_primary if is_primary is set
-- and the unit already has a current primary owner.
INSERT INTO unit_owners (estate_id, unit_id, user_id, is_primary)
VALUES (@estate_id, @unit_id, @user_id, @is_primary)
RETURNING *;

-- name: EndUnitOwnership :one
-- End a user's current ownership of a unit. The row is kept as history.
UPDATE unit_owners
SET ended_at = now()
WHERE estate_id = @estate_id
  AND unit_id = @unit_id
  AND user_id = @user_id
  AND ended_at IS NULL
RETURNING *;

-- name: ListCurrentOwnersForUnit :many
-- Current owners of a unit with their user record, primary owner first.
SELECT sqlc.embed(users), unit_owners.is_primary, unit_owners.created_at AS owned_since
FROM unit_owners
JOIN users ON users.id = unit_owners.user_id
WHERE unit_owners.estate_id = @estate_id
  AND unit_owners.unit_id = @unit_id
  AND unit_owners.ended_at IS NULL
  AND users.deleted_at IS NULL
ORDER BY unit_owners.is_primary DESC, unit_owners.created_at;

-- name: ListUnitsOwnedByUser :many
-- Units a user currently owns in an estate.
SELECT sqlc.embed(units), unit_owners.is_primary
FROM unit_owners
JOIN units ON units.id = unit_owners.unit_id
WHERE unit_owners.estate_id = @estate_id
  AND unit_owners.user_id = @user_id
  AND unit_owners.ended_at IS NULL
ORDER BY units.label;
