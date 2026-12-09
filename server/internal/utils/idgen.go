package utils

import (
	"crypto/rand"
	"math/big"
)

const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// RandomString 生成 crypto/rand 的 n 位 base62 字符串。
func RandomString(n int) string {
	b := make([]byte, n)
	max := big.NewInt(int64(len(alphabet)))
	for i := range b {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic(err)
		}
		b[i] = alphabet[v.Int64()]
	}
	return string(b)
}

// PublicID 生成对外标识，形如 u_7K3M9Q。
// 结构与长度不承诺稳定（01 §1.2），客户端不得解析。
func PublicID(prefix string, n int) string { return prefix + "_" + RandomString(n) }
