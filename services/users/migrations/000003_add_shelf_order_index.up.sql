-- the whole shelf of a user, newest first (GetShelf without a section, the shelf page of GetUser):
-- shelf_items_by_section only serves one section at a time, so without this index the whole
-- shelf of the user had to be sorted for every page
create index shelf_items_by_user on shelf_items (user_id, added_at desc, game_id);
