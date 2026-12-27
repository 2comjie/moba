package session

import (
	"sync"
	"sync/atomic"

	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/moba-server/internal/gate"
	"github.com/2comjie/moba-server/internal/timex"
	"github.com/2comjie/nnet"
	"github.com/2comjie/ntool/errorx"
)

type Session struct {
	conn       nnet.Connection
	uid        atomic.Uint64
	route      gate.Route
	lastActive atomic.Int64
	sendQueue  chan []byte
	done       chan struct{}

	sendMu     sync.Mutex
	closed     bool
	finalFrame []byte
}

func (s *Session) Uid() uint64 {
	return s.uid.Load()
}

// Route 仅在 Uid 发布后可读 绑定成功后不再变更
func (s *Session) Route() gate.Route {
	return s.route
}

func (s *Session) Touch() {
	s.lastActive.Store(timex.MonoNano())
}

// Send 将完整帧交给写循环 入队后由写循环持有切片
func (s *Session) Send(frame []byte) errorx.IErr {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.closed {
		return errcode.ErrSessionClosed
	}
	select {
	case s.sendQueue <- frame:
		return nil
	default:
		return errcode.ErrSendQueueFull
	}
}

func (s *Session) Close() error {
	if !s.stop(nil) {
		return nil
	}
	return s.conn.Close()
}

// CloseWithFrame 在断连前尽量写出最后一帧（如顶号或停服通知）避免对端误判为网络抖动触发死循环重连
func (s *Session) CloseWithFrame(frame []byte) {
	if len(frame) == 0 {
		_ = s.Close()
		return
	}
	s.stop(frame)
}

func (s *Session) stop(finalFrame []byte) bool {
	s.sendMu.Lock()
	if s.closed {
		s.sendMu.Unlock()
		return false
	}
	s.closed = true
	s.finalFrame = finalFrame
	close(s.done)
	s.sendMu.Unlock()
	return true
}

func (s *Session) writeLoop() {
	for {
		select {
		case <-s.done:
			s.flushFinalAndClose()
			return
		default:
		}

		select {
		case <-s.done:
			s.flushFinalAndClose()
			return
		case frame := <-s.sendQueue:
			if _, err := s.conn.Write(frame); err != nil {
				_ = s.Close()
				return
			}
		}
	}
}

func (s *Session) flushFinalAndClose() {
	if len(s.finalFrame) > 0 {
		_, _ = s.conn.Write(s.finalFrame)
	}
	_ = s.conn.Close()
}
