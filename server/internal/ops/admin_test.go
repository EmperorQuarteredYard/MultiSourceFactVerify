package ops

import "testing"

func TestValidateCreateAdmin(t *testing.T) {
	cases := []struct {
		name string
		in   CreateAdminInput
		ok   bool
	}{
		{"合法", CreateAdminInput{Email: "Ops@Example.com", Password: "Passw0rd!"}, true},
		{"邮箱缺 @", CreateAdminInput{Email: "ops", Password: "Passw0rd!"}, false},
		{"密码太短", CreateAdminInput{Email: "ops@example.com", Password: "Pw0rd"}, false},
		{"缺数字", CreateAdminInput{Email: "ops@example.com", Password: "Password"}, false},
		{"缺字母", CreateAdminInput{Email: "ops@example.com", Password: "12345678"}, false},
		{"非法 authority", CreateAdminInput{Email: "ops@example.com", Password: "Passw0rd!", Authority: "root"}, false},
		{"basic 合法", CreateAdminInput{Email: "ops@example.com", Password: "Passw0rd!", Authority: "basic"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := ValidateCreateAdmin(c.in); (err == nil) != c.ok {
				t.Fatalf("ok=%v，得到 err=%v", c.ok, err)
			}
		})
	}
}
