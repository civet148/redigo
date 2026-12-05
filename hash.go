package redigo

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/gomodule/redigo/redis"
)

// HashSet 设置 hash 中单个 field 的值，非基本类型会 JSON 序列化后存储。
func (r *Client) HashSet(key, field string, v any) (ret int64, err error) {
	data, err := encodeRedisValue(v)
	if err != nil {
		return 0, err
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("HSET", key, field, data)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// HashSetNX 仅当 hash 中 field 不存在时设置，返回是否设置成功。
func (r *Client) HashSetNX(key, field string, v any) (ok bool, err error) {
	data, err := encodeRedisValue(v)
	if err != nil {
		return false, err
	}

	conn, err := r.getConn()
	if err != nil {
		return false, err
	}
	defer conn.Close()

	reply, err := conn.Do("HSETNX", key, field, data)
	if err != nil {
		return false, err
	}
	if err = r.scanReply(reply, &ok); err != nil {
		return false, err
	}
	return ok, nil
}

// HashMSet 批量设置 hash 字段。v 支持 map[string]any、map[string]string、
// struct、[]any{field1, value1, field2, value2} 等形式。
func (r *Client) HashMSet(key string, v any) (ret int64, err error) {
	fieldValues, err := hashFieldValues(v)
	if err != nil {
		return 0, err
	}
	if len(fieldValues) == 0 {
		return 0, fmt.Errorf("hash field values cannot be empty")
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	args := make([]any, 0, len(fieldValues)+1)
	args = append(args, key)
	args = append(args, fieldValues...)
	reply, err := conn.Do("HSET", args...)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// HashGet 获取 hash 中单个 field 的值，非基本类型会自动 JSON 反序列化。
func (r *Client) HashGet(key, field string, v any) (ok bool, err error) {
	conn, err := r.getConn()
	if err != nil {
		return false, err
	}
	defer conn.Close()

	reply, err := conn.Do("HGET", key, field)
	if err != nil {
		return false, err
	}
	if reply == nil {
		return false, nil
	}
	return true, r.scanReply(reply, v)
}

// HashGetAll 获取 hash 的所有字段。
// v 可以是 *map[string]T（T 为基本类型）或 *struct（通过 redis tag 或字段名匹配）。
func (r *Client) HashGetAll(key string, v any) (err error) {
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	values, err := redis.Values(conn.Do("HGETALL", key))
	if err != nil {
		return err
	}

	dest := reflect.ValueOf(v)
	if dest.Kind() != reflect.Ptr || dest.IsNil() {
		return fmt.Errorf("v must be a non-nil pointer")
	}
	dest = dest.Elem()

	switch dest.Kind() {
	case reflect.Map:
		return r.scanHashToMap(values, dest)
	case reflect.Struct:
		return redis.ScanStruct(values, v)
	default:
		return fmt.Errorf("unsupported hash target type: %s", dest.Kind())
	}
}

func (r *Client) scanHashToMap(values []any, dest reflect.Value) error {
	keyType := dest.Type().Key()
	if keyType.Kind() != reflect.String {
		return fmt.Errorf("hash target map key must be string")
	}
	if dest.IsNil() {
		dest.Set(reflect.MakeMap(dest.Type()))
	}
	valueType := dest.Type().Elem()
	for i := 0; i+1 < len(values); i += 2 {
		field, err := redis.String(values[i], nil)
		if err != nil {
			return err
		}

		var value reflect.Value
		if valueType.Kind() == reflect.Interface {
			var s string
			if err = r.scanReply(values[i+1], &s); err != nil {
				return err
			}
			value = reflect.ValueOf(s).Convert(valueType)
		} else {
			value = reflect.New(valueType)
			if err = r.scanReply(values[i+1], value.Interface()); err != nil {
				return err
			}
			value = value.Elem()
		}
		dest.SetMapIndex(reflect.ValueOf(field).Convert(keyType), value)
	}
	return nil
}

// HashDel 删除 hash 中一个或多个 field。
func (r *Client) HashDel(key string, fields ...string) (ret int64, err error) {
	if len(fields) == 0 {
		return 0, fmt.Errorf("at least one field is required")
	}

	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	args := make([]any, 0, len(fields)+1)
	args = append(args, key)
	for _, field := range fields {
		args = append(args, field)
	}
	reply, err := conn.Do("HDEL", args...)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// HashExists 判断 hash 中 field 是否存在。
func (r *Client) HashExists(key, field string) (ok bool, err error) {
	conn, err := r.getConn()
	if err != nil {
		return false, err
	}
	defer conn.Close()

	reply, err := conn.Do("HEXISTS", key, field)
	if err != nil {
		return false, err
	}
	if err = r.scanReply(reply, &ok); err != nil {
		return false, err
	}
	return ok, nil
}

// HashLen 返回 hash 中 field 的数量。
func (r *Client) HashLen(key string) (n int64, err error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("HLEN", key)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &n); err != nil {
		return 0, err
	}
	return n, nil
}

// HashKeys 获取 hash 的所有 field 名称。
func (r *Client) HashKeys(key string, v any) (err error) {
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	values, err := redis.Values(conn.Do("HKEYS", key))
	if err != nil {
		return err
	}
	return redis.ScanSlice(values, v)
}

// HashValues 获取 hash 的所有 field 值。
func (r *Client) HashValues(key string, v any) (err error) {
	conn, err := r.getConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	values, err := redis.Values(conn.Do("HVALS", key))
	if err != nil {
		return err
	}
	return redis.ScanSlice(values, v)
}

// HashIncrBy 将 hash 中 field 的整数值增加 incr。
func (r *Client) HashIncrBy(key, field string, incr int64) (ret int64, err error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("HINCRBY", key, field, incr)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

// HashIncrByFloat 将 hash 中 field 的浮点数值增加 incr。
func (r *Client) HashIncrByFloat(key, field string, incr float64) (ret float64, err error) {
	conn, err := r.getConn()
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	reply, err := conn.Do("HINCRBYFLOAT", key, field, incr)
	if err != nil {
		return 0, err
	}
	if err = r.scanReply(reply, &ret); err != nil {
		return 0, err
	}
	return ret, nil
}

func hashFieldValues(v any) ([]any, error) {
	if v == nil {
		return nil, fmt.Errorf("hash values cannot be nil")
	}

	val := reflect.ValueOf(v)
	for val.Kind() == reflect.Ptr || val.Kind() == reflect.Interface {
		if val.IsNil() {
			return nil, fmt.Errorf("hash values cannot be nil")
		}
		val = val.Elem()
	}

	switch val.Kind() {
	case reflect.Map:
		if val.Type().Key().Kind() != reflect.String {
			return nil, fmt.Errorf("hash map key must be string")
		}
		keys := val.MapKeys()
		sort.Slice(keys, func(i, j int) bool {
			return keys[i].String() < keys[j].String()
		})
		args := make([]any, 0, len(keys)*2)
		for _, key := range keys {
			value, err := encodeRedisValue(val.MapIndex(key).Interface())
			if err != nil {
				return nil, err
			}
			args = append(args, key.String(), value)
		}
		return args, nil

	case reflect.Struct:
		t := val.Type()
		args := make([]any, 0, t.NumField()*2)
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			if field.PkgPath != "" {
				continue
			}
			name := field.Name
			if tag := field.Tag.Get("redis"); tag != "" {
				tagName := strings.Split(tag, ",")[0]
				if tagName == "-" {
					continue
				}
				if tagName != "" {
					name = tagName
				}
			} else if tag := field.Tag.Get("json"); tag != "" {
				tagName := strings.Split(tag, ",")[0]
				if tagName == "-" {
					continue
				}
				if tagName != "" {
					name = tagName
				}
			}
			value, err := encodeRedisValue(val.Field(i).Interface())
			if err != nil {
				return nil, err
			}
			args = append(args, name, value)
		}
		return args, nil

	case reflect.Slice, reflect.Array:
		if val.Len()%2 != 0 {
			return nil, fmt.Errorf("hash field-value pairs must have even length")
		}
		args := make([]any, 0, val.Len())
		for i := 0; i < val.Len(); i += 2 {
			field, ok := val.Index(i).Interface().(string)
			if !ok {
				return nil, fmt.Errorf("hash field name must be string")
			}
			value, err := encodeRedisValue(val.Index(i + 1).Interface())
			if err != nil {
				return nil, err
			}
			args = append(args, field, value)
		}
		return args, nil

	default:
		return nil, fmt.Errorf("unsupported hash values type: %s", val.Kind())
	}
}
