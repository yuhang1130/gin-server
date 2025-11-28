package utils

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// 密码策略常量 (符合NIST SP 800-63B)
const (
	MinLength       = 12  // 最小长度 (NIST建议至少8字符，但推荐12+)
	MaxLength       = 128 // 防止DoS攻击
	WorkFactor      = 14  // bcrypt工作因子 (2^14 = 16384 rounds)
	MinComplexity   = 3   // 必须满足的复杂度类型数
	MaxSimilarChars = 3   // 允许的最大连续相同字符
)

// 复杂度类型
const (
	HasLower = 1 << iota
	HasUpper
	HasDigit
	HasSpecial
)

// 密码字符集
var (
	lowerChars   = "abcdefghijklmnopqrstuvwxyz"
	upperChars   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digitChars   = "0123456789"
	specialChars = "!@#$%^&*()_+-=[]{}|;:,.<>?"
	allChars     = lowerChars + upperChars + digitChars + specialChars
)

// HashPassword 使用bcrypt安全哈希密码
func HashPassword(password string) (string, error) {
	// 1. 验证密码长度
	if len(password) < MinLength || len(password) > MaxLength {
		return "", fmt.Errorf("password length must be between %d and %d characters", MinLength, MaxLength)
	}

	// 2. 生成bcrypt哈希
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), WorkFactor)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}

	return string(hashedPassword), nil
}

// VerifyPassword 验证密码 (常量时间比较)
func VerifyPassword(hashedPassword, password string) error {
	// 1. 使用bcrypt验证 (内置常量时间比较)
	err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
	if err != nil {
		// 2. 增加固定延迟防止时序攻击
		addTimingDelay()
		return fmt.Errorf("invalid password")
	}
	return nil
}

// CheckPasswordStrength 检查密码强度
func CheckPasswordStrength(password string) (bool, []string) {
	var issues []string

	// 1. 长度检查
	if len(password) < MinLength {
		issues = append(issues, fmt.Sprintf("password must be at least %d characters long", MinLength))
	}
	if len(password) > MaxLength {
		issues = append(issues, fmt.Sprintf("password must be at most %d characters long", MaxLength))
	}

	// 2. 复杂度检查
	complexity := 0
	if hasLower(password) {
		complexity++
	} else {
		issues = append(issues, "password must contain at least one lowercase letter")
	}
	if hasUpper(password) {
		complexity++
	} else {
		issues = append(issues, "password must contain at least one uppercase letter")
	}
	if hasDigit(password) {
		complexity++
	} else {
		issues = append(issues, "password must contain at least one digit")
	}
	if hasSpecial(password) {
		complexity++
	} else {
		issues = append(issues, "password must contain at least one special character (!@#$%^&*)")
	}

	if complexity < MinComplexity {
		issues = append(issues, fmt.Sprintf("password must contain at least %d types of characters (lowercase, uppercase, digits, special)", MinComplexity))
	}

	// 3. 连续重复字符检查
	if hasTooManyRepeatedChars(password, MaxSimilarChars) {
		issues = append(issues, fmt.Sprintf("password cannot contain more than %d identical consecutive characters", MaxSimilarChars))
	}

	// 4. 常见密码检查 (简化版，实际应使用大型黑名单)
	if isCommonPassword(password) {
		issues = append(issues, "password is too common and easily guessable")
	}

	return len(issues) == 0, issues
}

// GenerateSecurePassword 生成符合策略的安全随机密码
func GenerateSecurePassword(length int) (string, error) {
	if length < MinLength || length > MaxLength {
		return "", fmt.Errorf("password length must be between %d and %d", MinLength, MaxLength)
	}

	// 确保包含所有必需的复杂度类型
	password := make([]byte, length)
	usedChars := make(map[byte]bool)

	// 1. 随机选择位置放置必需字符
	requiredChars := []struct {
		charSet string
		count   int
	}{
		{lowerChars, 1},
		{upperChars, 1},
		{digitChars, 1},
		{specialChars, 1},
	}

	for _, rc := range requiredChars {
		for i := 0; i < rc.count; i++ {
			pos, err := rand.Int(rand.Reader, big.NewInt(int64(length)))
			if err != nil {
				return "", err
			}
			idx := int(pos.Int64())

			// 确保位置未被占用
			for usedChars[byte(idx)] {
				pos, _ = rand.Int(rand.Reader, big.NewInt(int64(length)))
				idx = int(pos.Int64())
			}
			usedChars[byte(idx)] = true

			// 从字符集随机选择字符
			charIdx, err := rand.Int(rand.Reader, big.NewInt(int64(len(rc.charSet))))
			if err != nil {
				return "", err
			}
			password[idx] = rc.charSet[charIdx.Int64()]
		}
	}

	// 2. 填充剩余位置
	for i := 0; i < length; i++ {
		if !usedChars[byte(i)] {
			charIdx, err := rand.Int(rand.Reader, big.NewInt(int64(len(allChars))))
			if err != nil {
				return "", err
			}
			password[i] = allChars[charIdx.Int64()]
		}
	}

	return string(password), nil
}

// ResetToken 生成密码重置令牌 (安全随机)
func ResetToken(length int) (string, error) {
	if length < 32 { // 最小安全长度
		length = 64
	}
	token := make([]byte, length)
	if _, err := rand.Read(token); err != nil {
		return "", fmt.Errorf("failed to generate reset token: %w", err)
	}

	// 转换为URL安全的Base64
	encoded := make([]byte, base64.RawURLEncoding.EncodedLen(length))
	base64.RawURLEncoding.Encode(encoded, token)
	return string(encoded), nil
}

// 内部辅助函数

// hasLower 检查小写字母
func hasLower(s string) bool {
	for _, r := range s {
		if 'a' <= r && r <= 'z' {
			return true
		}
	}
	return false
}

// hasUpper 检查大写字母
func hasUpper(s string) bool {
	for _, r := range s {
		if 'A' <= r && r <= 'Z' {
			return true
		}
	}
	return false
}

// hasDigit 检查数字
func hasDigit(s string) bool {
	for _, r := range s {
		if '0' <= r && r <= '9' {
			return true
		}
	}
	return false
}

// hasSpecial 检查特殊字符
func hasSpecial(s string) bool {
	special := regexp.MustCompile(`[!@#$%^&*()_+\-=\[\]{}|;:,.<>?]`)
	return special.MatchString(s)
}

// hasTooManyRepeatedChars 检查连续重复字符
func hasTooManyRepeatedChars(s string, max int) bool {
	count := 1
	for i := 1; i < len(s); i++ {
		if s[i] == s[i-1] {
			count++
			if count > max {
				return true
			}
		} else {
			count = 1
		}
	}
	return false
}

// isCommonPassword 检查常见密码 (简化版)
// 实际生产环境应使用 https://github.com/danielmiessler/SecLists
func isCommonPassword(password string) bool {
	commonPasswords := map[string]struct{}{
		"password":     {},
		"123456":       {},
		"qwerty":       {},
		"admin":        {},
		"welcome":      {},
		"letmein":      {},
		"monkey":       {},
		"dragon":       {},
		"baseball":     {},
		"football":     {},
		"superman":     {},
		"batman":       {},
		"trustno1":     {},
		"iloveyou":     {},
		"starwars":     {},
		"12345678":     {},
		"123456789":    {},
		"1234567890":   {},
		"abcd1234":     {},
		"password1":    {},
		"passw0rd":     {},
		"p@ssw0rd":     {},
		"welcome123":   {},
		"admin123":     {},
		"qwerty123":    {},
		"1q2w3e4r":     {},
		"1qaz2wsx":     {},
		"abc123":       {},
		"password123":  {},
		"Password123!": {},
	}

	lower := strings.ToLower(password)
	_, found := commonPasswords[lower]
	return found
}

// addTimingDelay 添加固定延迟防止时序攻击
func addTimingDelay() {
	// 实际延迟时间应基于硬件性能测量
	// 这里使用100-300ms随机延迟
	delayMs, _ := rand.Int(rand.Reader, big.NewInt(200))
	time.Sleep(time.Duration(100+delayMs.Int64()) * time.Millisecond)
}

// ConstantTimeCompare 常量时间比较 (用于令牌等)
func ConstantTimeCompare(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}
