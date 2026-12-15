package symbols

import (
	"sort"
	"testing"
)

func TestMatchTiers(t *testing.T) {
	cases := []struct {
		q, c string
		tier int
	}{
		{"getUserById", "getUserById", TierExact},
		{"getuserbyid", "getUserById", TierExact},
		{"getUser", "getUserById", TierPrefix},
		{"gUB", "getUserById", TierHump},
		{"get_ub", "getUserById", TierHump},
		{"gubi", "getUserById", TierHump},
		{"usrbi", "getUserById", TierFuzzy},
		{"xyz", "getUserById", TierNone},
		{"hs", "HTTPServer", TierHump},
		{"gu", "get_user_by_id", TierHump},
		{"gubi", "get_user_by_id", TierHump},
	}
	for _, c := range cases {
		if got := Match(c.q, c.c); got.Tier != c.tier {
			t.Errorf("Match(%q, %q) tier = %d, want %d", c.q, c.c, got.Tier, c.tier)
		}
	}
	if pos := Match("gUB", "getUserById").Positions; len(pos) != 3 || pos[0] != 0 || pos[1] != 3 || pos[2] != 7 {
		t.Errorf("positions %v", pos)
	}
}

func TestMatchQualified(t *testing.T) {
	if r := MatchQualified("US.find", "findAll", "UserService"); r.Tier == TierNone {
		t.Fatal("US.find should match UserService.findAll")
	}
	if r := MatchQualified("US.find", "findAll", "OrderService"); r.Tier != TierNone {
		t.Fatal("container must match")
	}
}

func TestRankingOrder(t *testing.T) {
	cands := []string{"getUserByIdLegacy", "fetchUserBadge", "getUserById", "getUsers", "gub", "GetUserByIdHandler", "aGetUBx"}
	query := "getUser"
	type r struct {
		name  string
		score int
	}
	var rs []r
	for _, c := range cands {
		if m := Match(query, c); m.Tier != TierNone {
			rs = append(rs, r{c, m.Score})
		}
	}
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].score > rs[j].score })
	want := []string{"getUsers", "getUserById", "getUserByIdLegacy", "GetUserByIdHandler"}
	if len(rs) < len(want) {
		t.Fatalf("got %v", rs)
	}
	for i, w := range want {
		if rs[i].name != w {
			t.Fatalf("rank %d = %s, want %s (all %v)", i, rs[i].name, w, rs)
		}
	}
	// Exact beats prefix beats hump beats fuzzy.
	order := []struct{ q, c string }{{"user", "user"}, {"user", "userName"}, {"uN", "userName"}, {"usrn", "userName"}}
	prev := 1 << 30
	for _, o := range order {
		s := Match(o.q, o.c).Score
		if s >= prev {
			t.Fatalf("%q/%q score %d not below %d", o.q, o.c, s, prev)
		}
		prev = s
	}
}
