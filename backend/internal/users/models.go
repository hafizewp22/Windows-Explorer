package users

type User struct {
	ID            int64  `json:"id"`
	Email         string `json:"email"`
	DisplayName   string `json:"displayName"`
	CodeColorMode string `json:"codeColorMode"`
}
