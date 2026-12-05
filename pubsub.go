package redigo

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/gomodule/redigo/redis"
)

// PubSubMessage 表示一条订阅消息。
type PubSubMessage struct {
	Channel string // 消息来源频道
	Pattern string // 匹配的模式（PSubscribe 时有值）
	Data    []byte // 消息内容
}

// String 返回消息内容的字符串形式。
func (m *PubSubMessage) String() string {
	return string(m.Data)
}

// Unmarshal 将 JSON 消息内容反序列化到 v。
func (m *PubSubMessage) Unmarshal(v any) error {
	return json.Unmarshal(m.Data, v)
}

// Subscription 表示一个 pub/sub 订阅，使用完毕后需要调用 Close 释放连接。
type Subscription struct {
	conn     redis.Conn
	ps       redis.PubSubConn
	channels []string
	patterns []string
	closed   bool
}

// Publish 向指定频道发布消息，非基本类型会 JSON 序列化后发布。
func (r *Client) Publish(channel string, message any) (ret int64, err error) {
	data, err := encodeRedisValue(message)
	if err != nil {
		return 0, err
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("PUBLISH", channel, data)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// Subscribe 订阅一个或多个频道。
func (r *Client) Subscribe(channels ...string) (*Subscription, error) {
	if len(channels) == 0 {
		return nil, fmt.Errorf("at least one channel is required")
	}

	conn, err := r.getConn()
	if err != nil {
		return nil, err
	}
	ps := redis.PubSubConn{Conn: conn}
	args := stringArgs(channels)
	if err = ps.Subscribe(args...); err != nil {
		conn.Close()
		return nil, err
	}
	if err = waitPubSubAcks(ps, len(args)); err != nil {
		conn.Close()
		return nil, err
	}
	return &Subscription{
		conn:     conn,
		ps:       ps,
		channels: channels,
	}, nil
}

// PSubscribe 按模式订阅一个或多个频道。
func (r *Client) PSubscribe(patterns ...string) (*Subscription, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("at least one pattern is required")
	}

	conn, err := r.getConn()
	if err != nil {
		return nil, err
	}
	ps := redis.PubSubConn{Conn: conn}
	args := stringArgs(patterns)
	if err = ps.PSubscribe(args...); err != nil {
		conn.Close()
		return nil, err
	}
	if err = waitPubSubAcks(ps, len(args)); err != nil {
		conn.Close()
		return nil, err
	}
	return &Subscription{
		conn:     conn,
		ps:       ps,
		patterns: patterns,
	}, nil
}

// Receive 阻塞接收一条消息，订阅确认和 Pong 等通知会被自动忽略。
func (s *Subscription) Receive() (*PubSubMessage, error) {
	for {
		message, err := parsePubSubReply(s.ps.Receive())
		if err != nil {
			return nil, err
		}
		if message != nil {
			return message, nil
		}
	}
}

// ReceiveWithTimeout 在指定超时时间内接收一条消息。
func (s *Subscription) ReceiveWithTimeout(timeout time.Duration) (*PubSubMessage, error) {
	for {
		message, err := parsePubSubReply(s.ps.ReceiveWithTimeout(timeout))
		if err != nil {
			return nil, err
		}
		if message != nil {
			return message, nil
		}
	}
}

// Unsubscribe 取消订阅指定频道，不传参数时取消所有频道订阅。
func (s *Subscription) Unsubscribe(channels ...string) error {
	return s.ps.Unsubscribe(stringArgs(channels)...)
}

// PUnsubscribe 取消订阅指定模式，不传参数时取消所有模式订阅。
func (s *Subscription) PUnsubscribe(patterns ...string) error {
	return s.ps.PUnsubscribe(stringArgs(patterns)...)
}

// Close 取消当前订阅并关闭底层连接。
func (s *Subscription) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true

	if len(s.channels) > 0 {
		_ = s.ps.Unsubscribe()
	}
	if len(s.patterns) > 0 {
		_ = s.ps.PUnsubscribe()
	}
	return s.conn.Close()
}

func waitPubSubAcks(ps redis.PubSubConn, count int) error {
	for i := 0; i < count; i++ {
		switch reply := ps.Receive().(type) {
		case redis.Subscription:
			continue
		case error:
			return reply
		default:
			return fmt.Errorf("unexpected pubsub subscribe reply: %T", reply)
		}
	}
	return nil
}

func parsePubSubReply(reply any) (*PubSubMessage, error) {
	switch v := reply.(type) {
	case redis.Message:
		return &PubSubMessage{
			Channel: v.Channel,
			Pattern: v.Pattern,
			Data:    v.Data,
		}, nil
	case redis.Subscription, redis.Pong:
		// 订阅确认和心跳通知不需要返回给调用者
		return nil, nil
	case error:
		return nil, v
	default:
		return nil, fmt.Errorf("unexpected pubsub notification: %T", reply)
	}
}

func stringArgs(values []string) []any {
	args := make([]any, len(values))
	for i, value := range values {
		args[i] = value
	}
	return args
}
