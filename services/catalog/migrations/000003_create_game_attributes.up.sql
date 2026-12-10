-- The dictionaries of the values a game may have. games.categories and games.mechanics are
-- arrays, so a foreign key cannot guard them: the service and the seed command check them.
create table game_categories (
    name text primary key
);

create table game_mechanics (
    name text primary key
);

insert into game_categories (name) values
    ('Abstract'),
    ('Adventure'),
    ('Animals'),
    ('Bluffing'),
    ('Civilization'),
    ('Deduction'),
    ('Economic'),
    ('Family'),
    ('Fantasy'),
    ('Horror'),
    ('Medieval'),
    ('Memory'),
    ('Modern Age'),
    ('Party'),
    ('Science Fiction'),
    ('Strategy'),
    ('Thematic'),
    ('Trivia'),
    ('Wargame'),
    ('Word Game');

insert into game_mechanics (name) values
    ('Area Control'),
    ('Auction/Bidding'),
    ('Campaign / Battle Card Driven'),
    ('Cooperative'),
    ('Deck Building'),
    ('Dice Rolling'),
    ('Grid Movement'),
    ('Hand Management'),
    ('Modular Board'),
    ('Pattern Building'),
    ('Point to Point Movement'),
    ('Push Your Luck'),
    ('Set Collection'),
    ('Storytelling'),
    ('Tile Placement'),
    ('Trick-Taking'),
    ('Variable Player Powers'),
    ('Worker Placement');
