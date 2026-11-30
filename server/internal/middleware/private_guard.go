package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"server/internal/config"
	"server/internal/infra/ratelimit"
	"server/internal/model/dto"
	"server/internal/repository"
	"server/internal/utils"

	"github.com/gin-gonic/gin"
)

var defaultAuthToken = AuthToken()

// PrivateAccessGuard 动态私有化守卫
// 当后台开启「私有化访问」时，前台业务接口必须携带有效登录态或有效的订阅密钥（X-Provide-Key / ?key=）
func PrivateAccessGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := repository.GetSiteBasic()
		if !cfg.PrivateAccess {
			c.Next()
			return
		}

		expectedKey := strings.TrimSpace(cfg.ProvideKey)
		key := strings.TrimSpace(c.Query("key"))
		if key == "" {
			key = strings.TrimSpace(c.GetHeader("X-Provide-Key"))
		}

		// 1/2. 携带了 ProvideKey：正确放行，错误计入猜测次数
		if key != "" && expectedKey != "" {
			if !checkProvideKey(c, key, expectedKey) {
				return
			}
			c.Next()
			return
		}

		// 3. 已在网页端输入过观看密码（Cookie 凭证随密码变更自动失效）
		if viewPass, _ := c.Cookie(config.ViewPassCookieName); utils.VerifyViewPassToken(viewPass, expectedKey) {
			c.Next()
			return
		}

		// 4. 检查 Web 端用户 Token
		authToken, _ := c.Cookie(config.AuthCookieName)
		if authToken == "" {
			authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
			if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
				authToken = strings.TrimSpace(authHeader[7:])
			} else if authHeader != "" {
				authToken = authHeader
			}
			if authToken == "" {
				authToken = strings.TrimSpace(c.GetHeader("Token"))
			}
		}

		if authToken != "" {
			// 与后台一致：token 必须仍是该用户当前的有效登录（退出、禁用、换设备登录后立即失效）
			if uc, ok := repository.IsActiveUserToken(authToken); ok {
				c.Set("user_id", uc.ID)
				c.Set("role", uc.Role)
				c.Next()
				return
			}
		}

		// 5. 既未提供有效 key，又无有效登录态，明确提示私有化
		dto.CustomResult(http.StatusUnauthorized, dto.FAILED, gin.H{"private_access": true}, "该站点已开启私有化访问，请输入观看密码或登录账号", c)
		c.Abort()
	}
}

// ProvideKeyGuard TVBox/影视仓/客户端专属访问密钥校验
// 当开启私有化时：
// 1. 若未配置 ProvideKey，拒绝访问
// 2. 若未带 key，提示需要提供订阅密钥
// 3. 若配置了 ProvideKey，使用恒定时间校验 ?key= 或 Header X-Provide-Key
func ProvideKeyGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		cfg := repository.GetSiteBasic()
		if !cfg.PrivateAccess {
			c.Next()
			return
		}

		expectedKey := strings.TrimSpace(cfg.ProvideKey)
		if expectedKey == "" {
			dto.CustomResult(http.StatusForbidden, dto.FAILED, gin.H{"private_access": true}, "该软件源已开启私有化访问，但管理员未设置订阅密钥，请联系管理员", c)
			c.Abort()
			return
		}

		key := strings.TrimSpace(c.Query("key"))
		if key == "" {
			key = strings.TrimSpace(c.GetHeader("X-Provide-Key"))
		}

		if key == "" {
			dto.CustomResult(http.StatusUnauthorized, dto.FAILED, gin.H{"private_access": true}, "该软件源已开启私有化访问，请输入订阅密钥", c)
			c.Abort()
			return
		}

		if !checkProvideKey(c, key, expectedKey) {
			return
		}

		c.Next()
	}
}

var provideKeyLimiter = ratelimit.FailLimiter{
	Prefix: config.ProvideKeyFailKey,
	Max:    config.ProvideKeyMaxGuesses,
	Window: config.ProvideKeyFailWindow,
}

// checkProvideKey 校验订阅密钥；同一 IP 在窗口期内尝试过太多不同的错误密钥后，暂时拒绝该 IP 的所有密钥校验。
// 校验失败时已写入响应并 Abort，返回 false。
func checkProvideKey(c *gin.Context, key, expectedKey string) bool {
	ip := c.ClientIP()
	if provideKeyLimiter.BlockedDistinct(ip) {
		dto.CustomResult(http.StatusTooManyRequests, dto.FAILED, gin.H{"private_access": true}, "订阅密钥错误次数过多，请 10 分钟后再试", c)
		c.Abort()
		return false
	}
	if subtle.ConstantTimeCompare([]byte(key), []byte(expectedKey)) != 1 {
		provideKeyLimiter.FailDistinct(ip, key)
		dto.CustomResult(http.StatusForbidden, dto.FAILED, gin.H{"private_access": true}, "私有化订阅密钥错误，请核对后重试", c)
		c.Abort()
		return false
	}
	return true
}
