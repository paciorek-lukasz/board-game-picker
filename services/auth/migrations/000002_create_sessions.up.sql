-- A session is the chain of refresh tokens that starts with one sign-in.
create table sessions (
    id         bigint generated always as identity primary key,
    user_id    bigint      not null references credentials (user_id) on delete cascade,
    expires_at timestamptz not null -- the hard end of the session, refreshing does not move it
);

create table refresh_tokens (
    token_hash bytea primary key,
    session_id bigint      not null references sessions (id) on delete cascade,
    expires_at timestamptz not null, -- never later than the end of the session
    used_at    timestamptz           -- null = not used yet; a used token is kept to detect reuse
);

create index refresh_tokens_session_id on refresh_tokens (session_id);
