package httpx

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/errs"
	"ffhub-ticket/internal/model"
)

const sessionKey = "ticket_session"

// SetSession 写入当前请求的会话。
func SetSession(c *gin.Context, session *model.Session) { c.Set(sessionKey, session) }

// GetSession 读取当前请求的会话；中间件未写入时返回 nil。
func GetSession(c *gin.Context) *model.Session {
	value, ok := c.Get(sessionKey)
	if !ok {
		return nil
	}
	session, _ := value.(*model.Session)
	return session
}

// MustSession 读取会话，缺失时 panic；仅在 ParseSession 之后调用。
func MustSession(c *gin.Context) *model.Session {
	return c.MustGet(sessionKey).(*model.Session)
}

// ParseID 解析正整数路径参数。
func ParseID(c *gin.Context, name, item string) (int64, *errs.Error) {
	raw := c.Param(name)
	if raw == "" {
		return 0, errs.BadRequestError().AppendDetails("未提供" + item + " ID")
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errs.BadRequestError().AppendDetails(item + " ID 格式错误")
	}
	return id, nil
}

// ParseQueryPagination 解析 limit/offset：非法值回退默认值。
func ParseQueryPagination(c *gin.Context) (limit, offset int32) {
	limit = 20
	if i, err := strconv.ParseInt(c.Query("limit"), 10, 32); err == nil {
		limit = int32(i)
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 500 {
		limit = 500
	}
	if i, err := strconv.ParseInt(c.Query("offset"), 10, 32); err == nil && i > 0 {
		offset = int32(i)
	}
	return limit, offset
}

// ParseQueryBool 解析可选布尔 query 参数；空串返回 nil。
func ParseQueryBool(c *gin.Context, key string) (*bool, *errs.Error) {
	raw := c.Query(key)
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, errs.BadRequestError().AppendDetails(key + " 参数格式错误")
	}
	return &value, nil
}
