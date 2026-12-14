create table credentials (
    -- id of the user in the users service
    user_id       bigint primary key check (user_id > 0),
    username      text   not null check (username <> ''),
    password_hash text   not null check (password_hash <> ''),
    role          text   not null check (role in ('user', 'admin'))
);

-- usernames are unique regardless of letter case, as in the users service
create unique index credentials_username_lower_key on credentials (lower(username));
