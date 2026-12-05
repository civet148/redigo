package redigo

import (
	"fmt"
	"sort"

	"github.com/gomodule/redigo/redis"
)

// ZSetMember 用于接收带分值的 zset 查询结果。
type ZSetMember struct {
	Member string
	Score  float64
}

type zsetOptions struct {
	nx bool
	xx bool
	gt bool
	lt bool
	ch bool
}

// ZSetOption zset 写入选项。
type ZSetOption func(*zsetOptions)

func parseZSetOptions(opts ...ZSetOption) *zsetOptions {
	options := &zsetOptions{}
	for _, opt := range opts {
		opt(options)
	}
	return options
}

func (o *zsetOptions) args() []any {
	var args []any
	if o.nx {
		args = append(args, "NX")
	} else if o.xx {
		args = append(args, "XX")
	}
	if o.gt {
		args = append(args, "GT")
	} else if o.lt {
		args = append(args, "LT")
	}
	if o.ch {
		args = append(args, "CH")
	}
	return args
}

// WithZSetNX 仅添加不存在的成员。
func WithZSetNX() ZSetOption {
	return func(o *zsetOptions) {
		o.nx = true
	}
}

// WithZSetXX 仅更新已存在的成员。
func WithZSetXX() ZSetOption {
	return func(o *zsetOptions) {
		o.xx = true
	}
}

// WithZSetGT 仅当新分值大于当前分值时才更新。
func WithZSetGT() ZSetOption {
	return func(o *zsetOptions) {
		o.gt = true
	}
}

// WithZSetLT 仅当新分值小于当前分值时才更新。
func WithZSetLT() ZSetOption {
	return func(o *zsetOptions) {
		o.lt = true
	}
}

// WithZSetCH 返回发生变化的成员数量，而不是新增成员数量。
func WithZSetCH() ZSetOption {
	return func(o *zsetOptions) {
		o.ch = true
	}
}

// ZSetAdd 添加或更新一个 zset 成员，返回新增成员数量。
func (r *Client) ZSetAdd(key string, score float64, member any, opts ...ZSetOption) (ret int64, err error) {
	value, err := encodeRedisValue(member)
	if err != nil {
		return 0, err
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	options := parseZSetOptions(opts...)
	args := make([]any, 0, 5)
	args = append(args, key)
	args = append(args, options.args()...)
	args = append(args, score, value)
	reply, err := conn.Do("ZADD", args...)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// ZSetAddMulti 批量添加或更新 zset 成员，返回新增成员数量。
func (r *Client) ZSetAddMulti(key string, members map[string]float64, opts ...ZSetOption) (ret int64, err error) {
	if len(members) == 0 {
		return 0, fmt.Errorf("at least one member is required")
	}

	options := parseZSetOptions(opts...)
	args := make([]any, 0, len(members)*2+5)
	args = append(args, key)
	args = append(args, options.args()...)

	names := make([]string, 0, len(members))
	for member := range members {
		names = append(names, member)
	}
	sort.Strings(names)
	for _, member := range names {
		args = append(args, members[member], member)
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("ZADD", args...)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// ZSetRem 移除一个或多个 zset 成员，返回移除成员数量。
func (r *Client) ZSetRem(key string, members any) (ret int64, err error) {
	values, err := encodeRedisValues(unwind(members))
	if err != nil {
		return 0, err
	}
	if len(values) == 0 {
		return 0, fmt.Errorf("at least one member is required")
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	args := make([]any, 0, len(values)+1)
	args = append(args, key)
	args = append(args, values...)
	reply, err := conn.Do("ZREM", args...)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// ZSetRange 按索引范围获取 zset 成员（分值从低到高）。
func (r *Client) ZSetRange(key string, start, stop int64, v any) (err error) {
	return r.zsetRange("ZRANGE", key, start, stop, v)
}

// ZSetRevRange 按索引范围获取 zset 成员（分值从高到低）。
func (r *Client) ZSetRevRange(key string, start, stop int64, v any) (err error) {
	return r.zsetRange("ZREVRANGE", key, start, stop, v)
}

func (r *Client) zsetRange(cmd, key string, start, stop int64, v any) error {
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	values, err := redis.Values(conn.Do(cmd, key, start, stop))
	if err != nil {
		return err
	}
	return redis.ScanSlice(values, v)
}

// ZSetRangeWithScores 按索引范围获取成员及分值（分值从低到高）。
// v 支持 *[]ZSetMember 或 *map[string]float64。
func (r *Client) ZSetRangeWithScores(key string, start, stop int64, v any) (err error) {
	return r.zsetRangeWithScores("ZRANGE", key, start, stop, v)
}

// ZSetRevRangeWithScores 按索引范围获取成员及分值（分值从高到低）。
// v 支持 *[]ZSetMember 或 *map[string]float64。
func (r *Client) ZSetRevRangeWithScores(key string, start, stop int64, v any) (err error) {
	return r.zsetRangeWithScores("ZREVRANGE", key, start, stop, v)
}

func (r *Client) zsetRangeWithScores(cmd, key string, start, stop int64, v any) error {
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	values, err := redis.Values(conn.Do(cmd, key, start, stop, "WITHSCORES"))
	if err != nil {
		return err
	}
	return scanZSetWithScores(values, v)
}

// ZSetRangeByScore 按分值范围获取 zset 成员。
// min/max 支持 "-inf"、"+inf"、"(1" 等 Redis 分值表达式。
func (r *Client) ZSetRangeByScore(key string, min, max string, v any) (err error) {
	return r.zsetRangeByScore("ZRANGEBYSCORE", key, min, max, v)
}

// ZSetRevRangeByScore 按分值范围获取 zset 成员（分值从高到低）。
// max/min 参数顺序与 Redis ZREVRANGEBYSCORE 一致。
func (r *Client) ZSetRevRangeByScore(key string, max, min string, v any) (err error) {
	return r.zsetRangeByScore("ZREVRANGEBYSCORE", key, max, min, v)
}

func (r *Client) zsetRangeByScore(cmd, key, first, second string, v any) error {
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	values, err := redis.Values(conn.Do(cmd, key, first, second))
	if err != nil {
		return err
	}
	return redis.ScanSlice(values, v)
}

// ZSetScore 获取成员分值，成员不存在时 ok 为 false。
func (r *Client) ZSetScore(key string, member any) (score float64, ok bool, err error) {
	value, err := encodeRedisValue(member)
	if err != nil {
		return 0, false, err
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, false, err
	}
	defer conn.Close()

	reply, err := conn.Do("ZSCORE", key, value)
	if err != nil {
		return 0, false, err
	}
	if reply == nil {
		return 0, false, nil
	}
	if err = r.scanReply(reply, &score); err != nil {
		return 0, false, err
	}
	return score, true, nil
}

// ZSetRank 获取成员排名（分值从低到高），成员不存在时 ok 为 false。
func (r *Client) ZSetRank(key string, member any) (rank int64, ok bool, err error) {
	return r.zsetRank("ZRANK", key, member)
}

// ZSetRevRank 获取成员排名（分值从高到低），成员不存在时 ok 为 false。
func (r *Client) ZSetRevRank(key string, member any) (rank int64, ok bool, err error) {
	return r.zsetRank("ZREVRANK", key, member)
}

func (r *Client) zsetRank(cmd, key string, member any) (rank int64, ok bool, err error) {
	value, err := encodeRedisValue(member)
	if err != nil {
		return 0, false, err
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, false, err
	}
	defer conn.Close()

	reply, err := conn.Do(cmd, key, value)
	if err != nil {
		return 0, false, err
	}
	if reply == nil {
		return 0, false, nil
	}
	if err = r.scanReply(reply, &rank); err != nil {
		return 0, false, err
	}
	return rank, true, nil
}

// ZSetCard 返回 zset 的成员数量。
func (r *Client) ZSetCard(key string) (n int64, err error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("ZCARD", key)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &n); err != nil {
		return 0, err
	}
	return n, nil
}

// ZSetIncrBy 将成员分值增加 increment，返回增加后的分值。
func (r *Client) ZSetIncrBy(key string, increment float64, member any) (score float64, err error) {
	value, err := encodeRedisValue(member)
	if err != nil {
		return 0, err
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("ZINCRBY", key, increment, value)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &score); err != nil {
		return 0, err
	}
	return score, nil
}

func scanZSetWithScores(values []any, v any) error {
	if len(values)%2 != 0 {
		return fmt.Errorf("invalid zset withscores response")
	}

	members := make([]ZSetMember, 0, len(values)/2)
	for i := 0; i < len(values); i += 2 {
		member, err := redis.String(values[i], nil)
		if err != nil {
			return err
		}
		score, err := redis.Float64(values[i+1], nil)
		if err != nil {
			return err
		}
		members = append(members, ZSetMember{Member: member, Score: score})
	}

	switch dest := v.(type) {
	case *[]ZSetMember:
		*dest = members
		return nil
	case *map[string]float64:
		result := make(map[string]float64, len(members))
		for _, member := range members {
			result[member.Member] = member.Score
		}
		*dest = result
		return nil
	default:
		return fmt.Errorf("v must be *[]ZSetMember or *map[string]float64")
	}
}
