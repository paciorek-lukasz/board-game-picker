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
