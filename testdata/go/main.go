package main

import "fmt"

func main() {
	s := &UserService{}
	fmt.Println(GetUserByID(42), s.FindAll())
}
