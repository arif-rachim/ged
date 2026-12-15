package main

// UserService finds users.
type UserService struct{}

// GetUserByID returns a user name.
func GetUserByID(id int) string {
	return "user"
}

// FindAll returns every user.
func (s *UserService) FindAll() []string {
	return []string{GetUserByID(1), GetUserByID(2)}
}
