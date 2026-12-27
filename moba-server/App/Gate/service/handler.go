package service

import (
	"context"
	"errors"
	"time"

	"github.com/2comjie/moba-server/App/Gate/session"
	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/moba-server/internal/packet"
	clientpb "github.com/2comjie/moba-server/pb/client"
	packetpb "github.com/2comjie/moba-server/pb/packet"
	"github.com/2comjie/nnet"
	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
	"google.golang.org/protobuf/proto"
)

type sessionCtxKey struct{}

func (s *Server) onConnect(ctx context.Context, conn nnet.Connection) context.Context {
	current, err := s.sessions.Open(conn)
	if err != nil {
		logx.Warnf("reject gate connection remote %s err %+v", conn.RemoteAddr(), err)
		_ = conn.Close()
		return ctx
	}
	return context.WithValue(ctx, sessionCtxKey{}, current)
}

func (s *Server) onRequest(ctx context.Context, conn nnet.Connection) (err error) {
	// nnet 普通 TCP 不会自动根据返回错误关闭连接 协议或解码异常时在此显式断开
	defer func() {
		if err != nil {
			_ = conn.Close()
		}
	}()

	current, ok := ctx.Value(sessionCtxKey{}).(*session.Session)
	if !ok {
		return errors.New("missing session in context")
	}

	msg, err := packet.Decode(conn.Reader())
	if err != nil {
		return err
	}

	switch decoded := msg.(type) {
	case *packetpb.Ping:
		if current.Uid() == 0 {
			return errors.New("ping before bind")
		}
		current.Touch()
		frame, err := packet.Encode(&packetpb.Pong{
			Seq:            decoded.Seq,
			ServerTimeUnix: time.Now().UnixMilli(),
		})
		if err != nil {
			return err
		}
		return current.Send(frame)
	case *packetpb.Req:
		return s.handleReq(ctx, current, decoded)
	default:
		return errors.New("unsupported client packet type")
	}
}

func (s *Server) handleReq(ctx context.Context, current *session.Session, req *packetpb.Req) error {
	if clientpb.RouterId(req.Header.RouterId) == clientpb.RouterId_Bind {
		return s.handleBind(ctx, current, req)
	}

	uid := current.Uid()
	if uid == 0 {
		return s.sendRsp(current, req.Header, nil, errcode.ErrUnboundSession)
	}
	current.Touch()

	handler := s.routes[req.Header.RouterId]
	if handler == nil {
		return s.sendRsp(current, req.Header, nil, errcode.ErrNotFound.WithMsg("未注册业务路由"))
	}

	body, bizErr := handler(ctx, uid, req)
	return s.sendRsp(current, req.Header, body, bizErr)
}

func (s *Server) handleBind(ctx context.Context, current *session.Session, req *packetpb.Req) error {
	if current.Uid() != 0 {
		return s.sendRsp(current, req.Header, nil, errcode.ErrConflict.WithMsg("连接已完成绑定"))
	}

	bindReq := new(clientpb.BindReq)
	if err := proto.Unmarshal(req.Body, bindReq); err != nil {
		return err
	}

	uid, bizErr := s.tickets.Consume(ctx, s.ep.Index, bindReq.Ticket)
	if bizErr != nil {
		return s.sendRsp(current, req.Header, nil, bizErr)
	}
	if uid == 0 {
		return s.sendRsp(current, req.Header, nil, errcode.ErrInvalidTicket)
	}

	rspFrame, err := encodeRsp(req.Header, &clientpb.BindRsp{}, nil)
	if err != nil {
		return err
	}

	if err := s.sessions.Bind(ctx, uid, current, rspFrame); err != nil {
		if errors.Is(err, session.ErrRouteBind) {
			return s.sendRsp(current, req.Header, nil, errcode.ErrUnavailable.WithMsg("网关绑定暂不可用"))
		}
		return err
	}

	logx.Infof("session bound uid %d gate_index %d", uid, s.ep.Index)
	return nil
}

func (s *Server) sendRsp(current *session.Session, header *packetpb.Header, body proto.Message, bizErr errorx.IErr) error {
	frame, err := encodeRsp(header, body, bizErr)
	if err != nil {
		return err
	}
	return current.Send(frame)
}

func encodeRsp(header *packetpb.Header, body proto.Message, bizErr errorx.IErr) ([]byte, error) {
	rsp, err := packet.NewRsp(header, body, bizErr)
	if err != nil {
		return nil, err
	}
	return packet.Encode(rsp)
}
