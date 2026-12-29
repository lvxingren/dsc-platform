package engine

import "strings"

// LuhnOK 银行卡号 Luhn 校验。
func LuhnOK(value string) bool {
	digits := make([]int, 0, len(value))
	for _, c := range value {
		if c >= '0' && c <= '9' {
			digits = append(digits, int(c-'0'))
		}
	}
	if len(digits) < 13 || len(digits) > 19 {
		return false
	}
	total := 0
	for i := len(digits) - 1; i >= 0; i-- {
		n := digits[i]
		if (len(digits)-1-i)%2 == 1 {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		total += n
	}
	return total%10 == 0
}

var id18Weights = [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}

const id18Check = "10X98765432"

// ISO7064Mod112OK 中国居民身份证 18 位校验位（ISO 7064 MOD 11-2）。
func ISO7064Mod112OK(value string) bool {
	v := strings.ToUpper(strings.TrimSpace(value))
	if len(v) != 18 {
		return false
	}
	for i := 0; i < 17; i++ {
		if v[i] < '0' || v[i] > '9' {
			return false
		}
	}
	if !strings.ContainsRune("0123456789X", rune(v[17])) {
		return false
	}
	total := 0
	for i := 0; i < 17; i++ {
		total += int(v[i]-'0') * id18Weights[i]
	}
	return id18Check[total%11] == v[17]
}

// THNationalIDOK 泰国国民身份证 13 位校验位（mod 11）。
func THNationalIDOK(value string) bool {
	v := strings.TrimSpace(value)
	if len(v) != 13 {
		return false
	}
	for i := 0; i < 13; i++ {
		if v[i] < '0' || v[i] > '9' {
			return false
		}
	}
	total := 0
	for i := 0; i < 12; i++ {
		total += int(v[i]-'0') * (13 - i)
	}
	check := (11 - (total % 11)) % 10
	return check == int(v[12]-'0')
}

// Checkdigits 校验位算法注册表。
var Checkdigits = map[string]func(string) bool{
	"luhn":            LuhnOK,
	"iso7064_mod11_2": ISO7064Mod112OK,
	"th_national_id":  THNationalIDOK,
}
