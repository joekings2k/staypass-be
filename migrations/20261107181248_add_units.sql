-- +goose Up
-- Units are the physical addressable thing inside an estate. Ownership is a
-- join table, not a column, because family property routinely has co-owners
-- and an owner can change without the unit changing.
CREATE TYPE unit_status AS ENUM ('vacant', 'occupied', 'unavailable');

CREATE TABLE units (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  estate_id   uuid NOT NULL REFERENCES estates(id),
  label       text NOT NULL,              -- "Block C, Flat 4"
  block       text,
  unit_type   text,                       -- '2-bed', 'duplex' — free text in v1
  bedrooms    smallint,
  status      unit_status NOT NULL DEFAULT 'vacant',
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (estate_id, label),
  -- target for composite FKs: lets child tables guarantee their estate_id
  -- matches the unit's estate_id
  UNIQUE (id, estate_id)
);

CREATE INDEX idx_units_estate_status ON units (estate_id, status);

CREATE TRIGGER trg_units_updated BEFORE UPDATE ON units
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE unit_owners (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  estate_id   uuid NOT NULL REFERENCES estates(id),
  unit_id     uuid NOT NULL,
  user_id     uuid NOT NULL REFERENCES users(id),
  is_primary  boolean NOT NULL DEFAULT false,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  ended_at    timestamptz,                -- ownership history is kept, not deleted
  -- composite FK: an ownership row can't claim a different estate than its
  -- unit. No ON DELETE CASCADE: a unit with ownership history can't be
  -- deleted, so that history can't be wiped by accident.
  FOREIGN KEY (unit_id, estate_id) REFERENCES units (id, estate_id)
);

-- a person owns a unit once at a time; past ownerships stay queryable
CREATE UNIQUE INDEX uq_unit_owners_current
  ON unit_owners (unit_id, user_id) WHERE ended_at IS NULL;

-- at most one current primary owner per unit (co-owners are non-primary)
CREATE UNIQUE INDEX uq_unit_owners_primary
  ON unit_owners (unit_id) WHERE is_primary AND ended_at IS NULL;

CREATE INDEX idx_unit_owners_user ON unit_owners (user_id) WHERE ended_at IS NULL;

CREATE TRIGGER trg_unit_owners_updated BEFORE UPDATE ON unit_owners
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS unit_owners;
DROP TABLE IF EXISTS units;
DROP TYPE IF EXISTS unit_status;
