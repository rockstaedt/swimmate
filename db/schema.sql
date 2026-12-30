-- SwimMate database schema.
--
-- Matches the production database, which began as a Django app: that is
-- where the sequence names come from. Every statement is idempotent, so
-- the file can be applied to a new or an existing database:
--
--   psql "$DB_DSN" -f db/schema.sql

CREATE SEQUENCE IF NOT EXISTS auth_user_id_seq AS integer;

CREATE TABLE IF NOT EXISTS users (
    id          integer PRIMARY KEY DEFAULT nextval('auth_user_id_seq'),
    password    character varying(128) NOT NULL,
    last_login  timestamp with time zone,
    username    character varying(150) NOT NULL UNIQUE,
    first_name  character varying(150) NOT NULL,
    last_name   character varying(150) NOT NULL,
    email       character varying(254) NOT NULL,
    date_joined timestamp with time zone NOT NULL
);

ALTER SEQUENCE auth_user_id_seq OWNED BY users.id;

CREATE SEQUENCE IF NOT EXISTS tracks_track_id_seq;

CREATE TABLE IF NOT EXISTS swims (
    id         bigint PRIMARY KEY DEFAULT nextval('tracks_track_id_seq'),
    date       date NOT NULL,
    distance_m integer NOT NULL,
    assessment integer NOT NULL,
    user_id    integer NOT NULL REFERENCES users (id) DEFERRABLE INITIALLY DEFERRED
);

ALTER SEQUENCE tracks_track_id_seq OWNED BY swims.id;

CREATE INDEX IF NOT EXISTS swims_user_id_idx ON swims (user_id);

-- Session store of github.com/alexedwards/scs/postgresstore.
CREATE TABLE IF NOT EXISTS sessions (
    token  character(43) PRIMARY KEY,
    data   bytea NOT NULL,
    expiry timestamp(6) without time zone NOT NULL
);

CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions (expiry);
