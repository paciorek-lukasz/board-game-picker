create table shelf_items (
    user_id  bigint      not null references users (id) on delete cascade,
    -- id of a game in the catalog service: another database, so no foreign key
    game_id  bigint      not null check (game_id > 0),
    -- a game is in exactly one section at a time
    section  text        not null check (section in ('owned', 'wishlist')),
    rating   smallint    check (rating between 1 and 10),
    notes    text        check (char_length(notes) <= 1000),
    -- when the game entered its current section; changes when the game moves between sections
    added_at timestamptz not null default now(),
    primary key (user_id, game_id)
);

-- shelf pages: one section of a user, newest first
create index shelf_items_by_section on shelf_items (user_id, section, added_at desc, game_id);
