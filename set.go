package redigo

import (
	"fmt"

	"github.com/gomodule/redigo/redis"
)

// SetAdd 向集合添加一个或多个成员，返回新增成员数量。
func (r *Client) SetAdd(key string, members any) (ret int64, err error) {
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
	reply, err := conn.Do("SADD", args...)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// SetRem 从集合移除一个或多个成员，返回移除成员数量。
func (r *Client) SetRem(key string, members any) (ret int64, err error) {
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
	reply, err := conn.Do("SREM", args...)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// SetMembers 获取集合的所有成员。
func (r *Client) SetMembers(key string, v any) (err error) {
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	values, err := redis.Values(conn.Do("SMEMBERS", key))
	if err != nil {
		return err
	}
	return redis.ScanSlice(values, v)
}

// SetIsMember 判断成员是否属于集合。
func (r *Client) SetIsMember(key string, member any) (ok bool, err error) {
	value, err := encodeRedisValue(member)
	if err != nil {
		return false, err
	}

	conn, err := r.getConn()
	if err != nil {
		return false, err
	}
	defer conn.Close()

	reply, err := conn.Do("SISMEMBER", key, value)
	if err != nil {
		return false, err
	}
	if err = r.scanReply(reply, &ok); err != nil {
		return false, err
	}
	return ok, nil
}

// SetCard 返回集合的成员数量。
func (r *Client) SetCard(key string) (n int64, err error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("SCARD", key)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &n); err != nil {
		return 0, err
	}
	return n, nil
}

// SetPop 随机移除并返回集合中的一个或多个成员。
// n 为 0 时仅弹出一个成员并扫描到 v，n 大于 0 时弹出 n 个成员到切片 v。
func (r *Client) SetPop(key string, n int, v any) (err error) {
	if n < 0 {
		return fmt.Errorf("pop count cannot be negative")
	}

	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	if n == 0 {
		reply, err := conn.Do("SPOP", key)
		if err != nil {
			return err
		}
		return r.scanReply(reply, v)
	}

	values, err := redis.Values(conn.Do("SPOP", key, n))
	if err != nil {
		return err
	}
	return redis.ScanSlice(values, v)
}

// SetMove 将 member 从 source 集合移动到 destination 集合，返回是否移动成功。
func (r *Client) SetMove(source, destination string, member any) (ok bool, err error) {
	value, err := encodeRedisValue(member)
	if err != nil {
		return false, err
	}

	conn, err := r.getConn()
	if err != nil {
		return false, err
	}
	defer conn.Close()

	reply, err := conn.Do("SMOVE", source, destination, value)
	if err != nil {
		return false, err
	}
	if err = r.scanReply(reply, &ok); err != nil {
		return false, err
	}
	return ok, nil
}

// SetDiff 获取第一个集合与后续集合的差集。
func (r *Client) SetDiff(keys []string, v any) (err error) {
	return r.setOperation("SDIFF", keys, v)
}

// SetInter 获取所有集合的交集。
func (r *Client) SetInter(keys []string, v any) (err error) {
	return r.setOperation("SINTER", keys, v)
}

// SetUnion 获取所有集合的并集。
func (r *Client) SetUnion(keys []string, v any) (err error) {
	return r.setOperation("SUNION", keys, v)
}

func (r *Client) setOperation(cmd string, keys []string, v any) error {
	if len(keys) == 0 {
		return fmt.Errorf("at least one key is required")
	}

	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	args := make([]any, 0, len(keys))
	for _, key := range keys {
		args = append(args, key)
	}
	values, err := redis.Values(conn.Do(cmd, args...))
	if err != nil {
		return err
	}
	return redis.ScanSlice(values, v)
}
