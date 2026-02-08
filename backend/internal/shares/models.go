package shares

type Share struct {
	UserID     int64  `json:"userId"`
	Permission string `json:"permission"`
	User       *User  `json:"user,omitempty"`
}

type User struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
}
