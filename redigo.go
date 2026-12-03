package redigo

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/FZambia/sentinel/v2"
	"github.com/gomodule/redigo/redis"
	"github.com/mna/redisc"
)

const (
	RedisOK = "OK"
)

type Client struct {
	cluster      *redisc.Cluster // 集群模式连接池
	sentinelPool *redis.Pool     // 哨兵模式连接池
	options      *redigoOptions  // 配置选项
}

func NewClient(opts ...Option) *Client {
	options := newDefaultOptions()
	for _, opt := range opts {
		opt(options)
	}
	if err := checkParams(options); err != nil {
		panic(err.Error())
	}
	dialOptions := []redis.DialOption{
		redis.DialDatabase(options.db),
	}
	if options.password != "" {
		dialOptions = append(dialOptions, redis.DialPassword(options.password))
	}
	if options.connTimeout != nil {
		dialOptions = append(dialOptions, redis.DialConnectTimeout(*options.connTimeout))
	}
	if options.clientName != "" {
		dialOptions = append(dialOptions, redis.DialClientName(options.clientName))
	}
	if options.useTLS {
		dialOptions = append(dialOptions, redis.DialUseTLS(options.useTLS))
	}
	if options.skipVerify {
		dialOptions = append(dialOptions, redis.DialTLSSkipVerify(options.skipVerify))
	}
	if options.tlsConfig != nil {
		dialOptions = append(dialOptions, redis.DialTLSConfig(options.tlsConfig))
	}
	var pool *redis.Pool
	var cluster *redisc.Cluster
	var senti *sentinel.Sentinel
	if options.IsSentinel() { // 启用哨兵模式
		masterName := options.GetSentinelMasterName()
		if masterName == "" {
			panic("redis sentinel master name cannot be empty")
		}
		senti = &sentinel.Sentinel{
			Addrs:      options.GetAddresses(),
			MasterName: options.GetSentinelMasterName(),
			Dial: func(addr string) (redis.Conn, error) {
				// 连接哨兵时，推荐设置一个较短的超时时间（如几百毫秒），
				// 这是 Redis 官方对客户端连接哨兵的建议。
				timeout := 500 * time.Millisecond
				c, err := redis.DialTimeout("tcp", addr, timeout, timeout, timeout)
				if err != nil {
					return nil, err
				}
				//如果哨兵设置了密码，需要在这里进行认证
				if options.GetSentinelPassword() != "" {
					if _, err = c.Do("AUTH", options.GetSentinelPassword()); err != nil {
						c.Close()
						return nil, err
					}
				}
				return c, nil
			},
			Pool: nil,
		}
		pool = &redis.Pool{
			Dial: func() (redis.Conn, error) {
				addr, err := senti.MasterAddr()
				if err != nil {
					return nil, err
				}
				c, err := redis.Dial("tcp", addr, dialOptions...)
				if err != nil {
					return nil, err
				}
				var ok bool
				ok, err = sentinel.TestRole(c, "master")
				if err != nil || !ok {
					c.Close()
					if err != nil {
						return nil, err
					}
					return nil, fmt.Errorf("not master")
				}
				return c, nil
			},
			TestOnBorrow: func(c redis.Conn, t time.Time) error {
				var ok bool
				var err error
				if ok, err = sentinel.TestRole(c, "master"); err != nil {
					return fmt.Errorf("test role error: %s", err)
				}
				if !ok {
					return fmt.Errorf("not master on borrow")
				}
				return nil
			},
		}
	} else {
		cluster = &redisc.Cluster{
			StartupNodes: options.GetAddresses(),
			DialOptions:  dialOptions,
			CreatePool: func(address string, dialOptions ...redis.DialOption) (*redis.Pool, error) {
				return &redis.Pool{
					MaxIdle:         options.maxIdle,
					MaxActive:       options.maxActive,
					IdleTimeout:     options.idleTimeout,
					Wait:            options.Wait,
					MaxConnLifetime: options.MaxConnLifetime,
					Dial: func() (redis.Conn, error) {
						return redis.Dial("tcp", address, dialOptions...)
					},
					TestOnBorrow: func(c redis.Conn, t time.Time) error {
						_, err := c.Do("PING")
						return err
					},
				}, nil
			},
		}
	}
	return &Client{
		cluster:      cluster,
		sentinelPool: pool,
		options:      options,
	}
}

func newDefaultOptions() *redigoOptions {
	return &redigoOptions{
		address:     defaultAddress,
		password:    defaultPassword,
		db:          defaultDB,
		maxIdle:     5,
		maxActive:   10,
		idleTimeout: defaultIdleTimeout,
		Wait:        true,
	}
}

func (r *Client) IsSentinel() bool {
	return r.options.IsSentinel()
}

func (r *Client) Do(cmd string, args ...any) (any, error) {
	conn, err := r.getConn()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return conn.Do(cmd, args...)
}

func (r *Client) Get(key string, v any) (ok bool, err error) {
	conn, err := r.getConn()
	if err != nil {
		return false, err
	}
	defer conn.Close()

	reply, err := conn.Do("GET", key)
	if err != nil {
		if errors.Is(err, redis.ErrNil) {
			return false, nil
		}
		return false, err
	}
	if reply == nil {
		return false, nil
	}
	return true, r.scanReply(reply, v)
}

func (r *Client) Set(key string, v any, opts ...SetOption) error {
	options := parseSetOptions(opts...)

	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	var data any
	if isBasicType(v) {
		data = v
	} else {
		jsonData, err := json.Marshal(v)
		if err != nil {
			return err
		}
		data = string(jsonData)
	}
	var args = []any{
		key,
		data,
	}
	if options.ex != 0 {
		args = append(args, "EX", options.ex)
	} else if options.px != 0 {
		args = append(args, "PX", options.px)
	}
	if options.nx {
		args = append(args, "NX")
	} else if options.xx {
		args = append(args, "XX")
	}
	reply, err := conn.Do("SET", args...)
	if err != nil {
		return err
	}

	// 处理条件性设置选项的返回值
	if options.nx || options.xx {
		if reply == nil {
			if options.nx {
				return ErrKeyExists
			} else {
				return ErrKeyNotExists
			}
		}
	}

	// 检查是否为标准OK响应
	if err = checkOK(reply, err); err != nil {
		return err
	}
	return nil
}

func (r *Client) Del(key string) (int64, error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("DEL", key)
	if err != nil {
		return 0, err
	}

	var ret int64
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

func (r *Client) Exists(key string) (bool, error) {
	conn, err := r.getConn()
	if err != nil {
		return false, err
	}
	defer conn.Close()

	reply, err := conn.Do("EXISTS", key)
	if err != nil {
		return false, err
	}

	// 检查是否为标准OK响应
	if err = checkOK(reply, err); err != nil {
		return false, err
	}
	return true, nil
}

func (r *Client) TTL(key string) (int64, error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("TTL", key)
	if err != nil {
		return 0, err
	}

	var ttl int64
	if err = r.scanReply(reply, &ttl); err != nil {
		return 0, err
	}
	return ttl, nil
}

func (r *Client) Expire(key string, expiration time.Duration) error {
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	reply, err := conn.Do("EXPIRE", key, expiration.Seconds())
	if err != nil {
		return err
	}

	// 检查是否为标准OK响应
	if err = checkOK(reply, err); err != nil {
		return err
	}
	return nil
}

// Incr increment the value of a key by 1 if v is nil, otherwise v must be an integer or float number
func (r *Client) Incr(key string, v any) (ret int64, err error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	var incr = "INCR"
	var args []any
	if v != nil {
		switch v.(type) {
		case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
			incr = "INCRBY"
		case float32, float64:
			incr = "INCRBYFLOAT"
		default:
			panic("value must be an integer or float number")
		}
	}
	args = append(args, key)
	if v != nil {
		args = append(args, v)
	}
	var reply any
	if reply, err = conn.Do(incr, args...); err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

func (r *Client) Decr(key string, v ...int64) (ret int64, err error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var delta = int64(1)
	if len(v) != 0 {
		delta = v[0]
	}
	var reply any
	reply, err = conn.Do("DECRBY", key, delta)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

func (r *Client) ListPush(key string, v any, opts ...ListOption) (ret int64, err error) {
	options := parseListOptions(opts...)
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	var args []any
	var values []any
	values = unwind(v)
	args = append(args, key)
	args = append(args, values...)

	var reply any
	if options.right {
		if options.block {
			reply, err = conn.Do("BRPUSH", args...)
		} else {
			reply, err = conn.Do("RPUSH", args...)
		}
	} else {
		if options.block {
			reply, err = conn.Do("BLPUSH", args...)
		} else {
			reply, err = conn.Do("LPUSH", args...)
		}
	}
	if err != nil {
		return 0, err
	}

	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// 阻塞模式(BRPOP/BLPOP) n表示超时时间(s), 否则n表示取值个数
func (r *Client) ListPop(key string, n int, v any, opts ...ListOption) (err error) {
	options := parseListOptions(opts...)
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	var reply any
	if options.right {
		if options.block {
			reply, err = conn.Do("BRPOP", key, n)
		} else {
			reply, err = conn.Do("RPOP", key, n)
		}
	} else {
		if options.block {
			reply, err = conn.Do("BLPOP", key, n)
		} else {
			reply, err = conn.Do("LPOP", key, n)
		}
	}
	if err != nil {
		return err
	}

	values, err := redis.Values(reply, err)
	if err != nil {
		return err
	}

	// 将结果扫描到切片
	if err = redis.ScanSlice(values, v); err != nil {
		return err
	}
	return nil
}

func (r *Client) ListLen(key string) (n int64, err error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("LLEN", key)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &n); err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Client) ListRange(key string, start, stop int64, v any) (err error) {
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	// 执行 LRANGE 命令
	values, err := redis.Values(conn.Do("LRANGE", key, start, stop))
	if err != nil {
		return err
	}

	// 将结果扫描到切片
	if err = redis.ScanSlice(values, v); err != nil {
		return err
	}
	return nil
}
