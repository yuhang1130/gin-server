package response

// 通用成功状态码
const (
	SuccessCode = 0 // 成功
)

// 通用错误状态码 (1000-1999)
const (
	UnknownError         = 1000 // 未知错误
	BadRequest           = 1001 // 请求错误
	Unauthorized         = 1002 // 未授权
	Forbidden            = 1003 // 禁止访问
	NotFound             = 1004 // 未找到
	MethodNotAllowed     = 1005 // 方法不允许
	RequestTimeout       = 1006 // 请求超时
	TooManyRequests      = 1007 // 请求过于频繁
	PayloadTooLarge      = 1008 // 请求实体过大
	UnsupportedMediaType = 1009 // 不支持的媒体类型
	RateLimit            = 1010 // 频率限制
	InternalServerError  = 1011 // 内部服务器错误
	NotImplemented       = 1012 // 未实现
	ServiceUnavailable   = 1013 // 服务不可用
	GatewayTimeout       = 1014 // 网关超时
)

// 验证相关错误状态码 (7000-7999)
const (
	ValidationError           = 7001 // 验证错误
	ValidationFieldRequired   = 7002 // 必填字段缺失
	ValidationFieldTypeError  = 7003 // 字段类型错误
	ValidationFieldValueError = 7004 // 字段值错误
	ValidationFieldFormat     = 7005 // 字段格式错误
)

// 业务逻辑错误状态码 (8000-8999)
const (
	BusinessRuleViolation     = 8001 // 违反业务规则
	BusinessResourceExhausted = 8002 // 资源耗尽
	BusinessOperationInvalid  = 8003 // 操作无效
)

// 第三方服务错误状态码 (9000-9999)
const (
	ThirdPartyServiceError = 9001 // 第三方服务错误
	ThirdPartyAPITimeout   = 9002 // 第三方API超时
	ThirdPartyAPIError     = 9003 // 第三方API错误
)
