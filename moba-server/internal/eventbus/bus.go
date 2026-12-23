package eventbus

import (
	"context"
	"encoding/json"

	"github.com/2comjie/ntool/errorx"
	"github.com/2comjie/ntool/logx"
	"github.com/redis/go-redis/v9"
)

type Bus struct {
	rc     redis.UniversalClient
	prefix string
}

func New(rc redis.UniversalClient, prefix string) *Bus {
	return &Bus{
		rc:     rc,
		prefix: prefix,
	}
}

func (b *Bus) Channel(topic string) string {
	return b.prefix + ":" + topic
}

func (b *Bus) Publish[T any](ctx context.Context, topic string, v T) errorx.IErr {
	payload, err := json.Marshal(v)
	if err != nil {
		return errorx.NewStringErr(err.Error())
	}
	err = b.rc.Publish(ctx, b.Channel(topic), payload).Err()
	if err != nil {
		return errorx.NewStringErr(err.Error())
	}
	return nil
}

func (b *Bus) Subscribe[T any](ctx context.Context, topic string, handler func(v T)) errorx.IErr {
	subscription := b.rc.Subscribe(ctx, b.Channel(topic))
	defer subscription.Close()

	events := subscription.ChannelWithSubscriptions()
	for {
		select {
		case <-ctx.Done():
			return errorx.NewStringErr(ctx.Err().Error())
		case event, open := <-events:
			if !open {
				return nil
			}
			message, ok := event.(*redis.Message)
			if !ok {
				continue
			}
			var v T
			err := json.Unmarshal([]byte(message.Payload), &v)
			if err != nil {
				logx.Warnf("解析事件失败 topic %s err %+v", topic, err)
				continue
			}
			handler(v)
		}
	}
}
