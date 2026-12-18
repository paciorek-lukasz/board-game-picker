-- Back to the simplified dictionaries of 000003. Games that use the real values do not fit them: after
-- going down, reload the sample data from the earlier fixture (`make db-reset`) or the games stay as they are.
delete from game_categories;
delete from game_mechanics;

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
