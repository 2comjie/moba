package errcode

import "github.com/2comjie/ntool/errorx"

const (
	CodeOk int32 = 0
)

var (
	// 1xxx 通用系统与协议错误
	ErrInvalidParam    = errorx.New(1001, "请求参数错误")
	ErrUnauthorized    = errorx.New(1002, "未登录或凭证已失效")
	ErrForbidden       = errorx.New(1003, "无权限执行该操作")
	ErrNotFound        = errorx.New(1004, "目标不存在")
	ErrConflict        = errorx.New(1005, "状态冲突")
	ErrTooManyRequests = errorx.New(1006, "请求过于频繁")
	ErrInternal        = errorx.New(1007, "服务器内部错误")
	ErrUnavailable     = errorx.New(1008, "服务暂不可用")
	ErrMaintenance     = errorx.New(1009, "服务器维护中")

	// 2xxx Gate 网关会话错误
	ErrInvalidTicket      = errorx.New(2001, "网关票据无效或已过期")
	ErrUnboundSession     = errorx.New(2002, "连接尚未完成绑定")
	ErrSessionClosed      = errorx.New(2003, "连接已关闭")
	ErrSendQueueFull      = errorx.New(2004, "发送队列已满")
	ErrTooManyConnections = errorx.New(2005, "网关连接数已达上限")

	// 3xxx Matcher 匹配错误
	ErrAlreadyMatching = errorx.New(3001, "已在匹配队列中")
	ErrNotInMatchQueue = errorx.New(3002, "未在匹配队列中")

	// 4xxx Game 战斗房间错误
	ErrRoomNotFound       = errorx.New(4001, "战斗房间不存在")
	ErrRoomFull           = errorx.New(4002, "战斗房间已满")
	ErrInvalidBattleToken = errorx.New(4003, "战斗凭证无效或已过期")
	ErrBattleAlreadyEnded = errorx.New(4004, "对局已结束")
)

func From(err error) errorx.IErr {
	return errorx.From(err, ErrInternal)
}
