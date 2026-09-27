package domain

type User struct {
    ID          int64   `json:"id"`
    Username    string  `json:"username"`
    Email       string  `json:"email,omitempty"`
    DisplayName string  `json:"display_name,omitempty"`
    Bio         string  `json:"bio,omitempty"`
    Country     string  `json:"country,omitempty"`
    JoinedAt    string  `json:"joined_at,omitempty"`
    LastLoginAt *string `json:"last_login_at,omitempty"`
    IsActive    bool    `json:"is_active"`
    Role        string  `json:"role"` // user, moderator, admin
	Shelf *Shelf `json:"shelf,omitempty"`
}

type Shelf struct {
	Owned 	[]ShelfItem 
	Wishlist []ShelfItem
	Borrowed []ShelfItem
	Retired []ShelfItem
}