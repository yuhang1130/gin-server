package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func SuccessFunc(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Response{
		Code:    SuccessCode,
		Message: "success",
		Data:    data,
	})
}

func ErrorFunc(c *gin.Context, code int, message string) {
	c.JSON(http.StatusOK, Response{
		Code:    code,
		Message: message,
	})
}

func BadRequestFunc(c *gin.Context, message string) {
	ErrorFunc(c, BadRequest, message)
}

func UnauthorizedFunc(c *gin.Context, message string) {
	ErrorFunc(c, Unauthorized, message)
}

func ForbiddenFunc(c *gin.Context, message string) {
	ErrorFunc(c, Forbidden, message)
}

func NotFoundFunc(c *gin.Context, message string) {
	ErrorFunc(c, NotFound, message)
}

func InternalServerErrorFunc(c *gin.Context, message string) {
	ErrorFunc(c, InternalServerError, message)
}

func TooManyRequestsFunc(c *gin.Context, message string) {
	c.JSON(http.StatusTooManyRequests, Response{
		Code:    TooManyRequests,
		Message: message,
	})
}

func ValidationErrorFunc(c *gin.Context, message string) {
	if message == "" {
		message = "参数验证失败"
	}
	ErrorFunc(c, ValidationError, message)
}

func UnknownErrorFunc(c *gin.Context, message string) {
	ErrorFunc(c, UnknownError, message)
}
