// Answers of the gateway, written by hand from services/gateway/README.md (there is no OpenAPI file).
// They are checked against the real gateway by the end-to-end tests, not by the compiler.

export type Role = "user" | "admin";

export interface SignedInAnswer {
  user_id: number;
  access_token: string;
  access_token_expires_at: string;
}

export interface RefreshedAnswer {
  access_token: string;
  access_token_expires_at: string;
}

export interface OwnProfile {
  id: number;
  username: string;
  display_name: string;
  bio: string;
  country: string;
  joined_at: string;
  is_active: boolean;
  role: Role;
}

export interface Credentials {
  username: string;
  password: string;
}

export interface Registration extends Credentials {
  display_name: string;
}

export interface GameStats {
  users_rated: number;
  average: number;
  bayes_average: number;
  owned: number;
}

/** Fields that the catalog does not know are left out of the answer, so most of them are optional. */
export interface Game {
  id: number;
  type: string;
  name: string;
  description: string;
  year_published?: number;
  min_players?: number;
  max_players?: number;
  playing_time?: number;
  min_play_time?: number;
  max_play_time?: number;
  min_age?: number;
  mechanics: string[];
  categories: string[];
  stats?: GameStats;
}

export interface GamesPage {
  total: number;
  games: Game[];
}

export interface GameAttributes {
  mechanics: string[];
  categories: string[];
}

export type ShelfSection = "owned" | "wishlist";

export interface ShelfItem {
  game_id: number;
  section: ShelfSection;
  rating?: number;
  notes?: string;
  added_at: string;
  /** Missing when the catalog no longer knows the game (and in the answer to a write). */
  game?: Game;
}

export interface ShelfPage {
  total: number;
  items: ShelfItem[];
}
