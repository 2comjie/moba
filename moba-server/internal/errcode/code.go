package errcode

import "github.com/2comjie/ntool/errorx"

const (
	CodeOk int32 = 0

	// 1xxx 通用系统与协议错误
	CodeInvalidParam    int32 = 1001
	CodeUnauthorized    int32 = 1002
	CodeForbidden       int32 = 1003
	CodeNotFound        int32 = 1004
	CodeConflict        int32 = 1005
	CodeTooManyRequests int32 = 1006
	CodeInternal        int32 = 1007
	CodeUnavailable     int32 = 1008

	// 2xxx Gate 网关会话错误
	CodeInvalidTicket  int32 = 2001
	CodeUnboundSession int32 = 2002
	CodeSessionClosed  int32 = 2003

	// 3xxx Matcher 匹配错误
	CodeAlreadyMatching int32 = 3001
	CodeNotInMatchQueue int32 = 3002

	// 4xxx Game 战斗房间错误
	CodeRoomNotFound       int32 = 4001
	CodeRoomFull           int32 = 4002
	CodeInvalidBattleToken int32 = 4003
	CodeBattleAlreadyEnded int32 = 4004
)

var (
	ErrInvalidParam    = errorx.New(CodeInvalidParam, "请求参数错误")
	ErrUnauthorized    = errorx.New(CodeUnauthorized, "未登录或凭证已失效")
	ErrForbidden       = errorx.New(CodeForbidden, "无权限执行该操作")
	ErrNotFound        = errorx.New(CodeNotFound, "目标不存在")
	ErrConflict        = errorx.New(CodeConflict, "状态冲突")
	ErrTooManyRequests = errorx.New(CodeTooManyRequests, "请求过于频繁")
	ErrInternal        = errorx.New(CodeInternal, "服务器内部错误")
	ErrUnavailable     = errorx.New(CodeUnavailable, "服务暂不可用")

	ErrInvalidTicket  = errorx.New(CodeInvalidTicket, "网关票据无效或已过期")
	ErrUnboundSession = errorx.New(CodeUnboundSession, "连接尚未完成绑定")
	ErrSessionClosed  = errorx.New(CodeSessionClosed, "连接已关闭")

	ErrAlreadyMatching = errorx.New(CodeAlreadyMatching, "已在匹配队列中")
	ErrNotInMatchQueue = errorx.New(CodeNotInMatchQueue, "未在匹配队列中")

	ErrRoomNotFound       = errorx.New(CodeRoomNotFound, "战斗房间不存在")
	ErrRoomFull           = errorx.New(CodeRoomFull, "战斗房间已满")
	ErrInvalidBattleToken = errorx.New(CodeInvalidBattleToken, "战斗凭证无效或已过期")
	ErrBattleAlreadyEnded = errorx.New(CodeBattleAlreadyEnded, "对局已结束")
)

func From(err error) errorx.IErr {
	return errorx.From(err, ErrInternal)
}
