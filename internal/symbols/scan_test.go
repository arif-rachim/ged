package symbols

import (
	"fmt"
	"strings"
	"testing"
)

func summary(syms []Symbol) string {
	var parts []string
	for _, s := range syms {
		name := s.Name
		if s.Container != "" {
			name = s.Container + "." + name
		}
		parts = append(parts, fmt.Sprintf("%s%s@%d:%d", s.Kind.Badge(), name, s.Line+1, s.Col))
	}
	return strings.Join(parts, " ")
}

func TestScanners(t *testing.T) {
	cases := []struct {
		lang, src, want string
	}{
		{"typescript", `export interface User { id: number }
export type ID = string;
export enum Color { Red }
export function getUserById(id: ID): User {
  return { id: 1 };
}
export class UserService {
  private cache = new Map();
  constructor() {}
  async findAll(): Promise<User[]> {
    if (x) {
      return [];
    }
  }
  static create() { return new UserService(); }
  handle = (e: Event) => {};
}
export const MAX_USERS = 10;
const helpers = {
  format(x) {
    return x;
  },
};
export const fetchUser = async (id) => id;
let counter = 0;
export default UserService;`,
			"IUser@1:17 TID@2:12 EColor@3:12 ƒgetUserById@4:16 CUserService@7:13 mUserService.constructor@9:2 mUserService.findAll@10:8 mUserService.create@15:9 mUserService.handle@16:2 KMAX_USERS@18:13 ohelpers@19:6 mhelpers.format@20:2 ƒfetchUser@24:13 ocounter@25:4"},
		{"javascriptreact", `function App() {
  return <div/>;
}
export default function Page() {}
const Button = () => <button/>;`,
			"ƒApp@1:9 ƒPage@4:24 ƒButton@5:6"},
		{"python", `MAX_USERS = 10
config: dict = {}

def get_user_by_id(user_id):
    return user_id

class UserService:
    def find_all(self):
        pass

    async def fetch(self):
        pass

def after():
    pass`,
			"KMAX_USERS@1:0 oconfig@2:0 ƒget_user_by_id@4:4 CUserService@7:6 mUserService.find_all@8:8 mUserService.fetch@11:14 ƒafter@14:4"},
		{"go", `package x

const Max = 1

var (
	cache = map[string]int{}
)

type (
	ID string
)

type UserService struct {
	n int
}

type Finder interface {
	Find() string
}

func GetUserByID(id int) string { return "" }

func (s *UserService) FindAll() []string { return nil }

func (Generic[T]) Do() {}`,
			"KMax@3:6 ocache@6:1 TID@10:1 CUserService@13:5 IFinder@17:5 ƒGetUserByID@21:5 mUserService.FindAll@23:22 mGeneric.Do@25:18"},
		{"bash", `greet_user() {
  echo hi
}
function cleanup {
  :
}`, "ƒgreet_user@1:0 ƒcleanup@4:9"},
		{"markdown", "# Title\n\n```sh\n# not a heading\n```\n\n## Setup ##\n", "#Title@1:2 #Setup@7:3"},
		{"yaml", "name: ci\non:\n  push:\n    branches: [main]\njobs:\n  build:\n    runs-on: ubuntu\n", "kname@1:0 kon@2:0 kon.push@3:2 kjobs@5:0 kjobs.build@6:2"},
	}
	for _, c := range cases {
		got := summary(Scan("/x/f", c.lang, c.src))
		if got != c.want {
			t.Errorf("%s:\n got  %s\n want %s", c.lang, got, c.want)
		}
	}
}
