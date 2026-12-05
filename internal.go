package redigo

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/gomodule/redigo/redis"
)

func isBasicType(v interface{}) bool {
	if v == nil {
		return true
	}

	t := reflect.TypeOf(v)
	switch t.Kind() {
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	case reflect.Slice:
		// 检查是否是[]byte
		return t.Elem().Kind() == reflect.Uint8
	default:
		return false
	}
}

// encodeRedisValue 将基本类型直接返回，其它类型统一 JSON 序列化为字符串，
// 保证 Set/Hash/PubSub 等写入逻辑使用同一种编码方式。
func encodeRedisValue(v any) (any, error) {
	if isBasicType(v) {
		return v, nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func encodeRedisValues(values []any) ([]any, error) {
	encoded := make([]any, len(values))
	for i, value := range values {
		v, err := encodeRedisValue(value)
		if err != nil {
			return nil, err
		}
		encoded[i] = v
	}
	return encoded, nil
}

func checkOK(reply any, err error) error {
	if err != nil {
		return err
	}
	ok, okErr := reply.(string)
	if !okErr || ok != RedisOK {
		return fmt.Errorf("%w: %v", ErrInvalidResponse, reply)
	}
	return nil
}

func (r *Client) getConn() (conn redis.Conn, err error) {
	if r.IsSentinel() {
		if r.sentinelPool == nil {
			return nil, errors.New("sentinel pool is nil")
		}
		conn = r.sentinelPool.Get()
	} else {
		if r.cluster == nil {
			return nil, errors.New("cluster pool is nil")
		}
		conn = r.cluster.Get()
	}
	if err = conn.Err(); err != nil {
		return nil, err
	}
	return conn, nil
}

func (r *Client) scanReply(reply any, v any) error {
	if reply == nil {
		return redis.ErrNil
	}
	val := reflect.ValueOf(v)
	if val.Kind() != reflect.Ptr || val.IsNil() {
		return errors.New("v must be a non-nil pointer")
	}

	elemVal := val.Elem()
	switch elemVal.Kind() {
	case reflect.String:
		s, err := redis.String(reply, nil)
		if err != nil {
			return err
		}
		elemVal.SetString(s)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, err := redis.Int64(reply, nil)
		if err != nil {
			return err
		}
		elemVal.SetInt(i)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u, err := redis.Uint64(reply, nil)
		if err != nil {
			return err
		}
		elemVal.SetUint(u)
	case reflect.Float32, reflect.Float64:
		f, err := redis.Float64(reply, nil)
		if err != nil {
			return err
		}
		elemVal.SetFloat(f)
	case reflect.Bool:
		b, err := redis.Bool(reply, nil)
		if err != nil {
			return err
		}
		elemVal.SetBool(b)
	case reflect.Slice, reflect.Array:
		if elemVal.Type().Elem().Kind() == reflect.Uint8 {
			// 处理[]byte类型
			b, err := redis.Bytes(reply, nil)
			if err != nil {
				return err
			}
			elemVal.SetBytes(b)
		} else {
			// 其他切片类型尝试JSON反序列化
			data, err := redis.Bytes(reply, nil)
			if err != nil {
				return err
			}
			return json.Unmarshal(data, v)
		}
	default:
		// 尝试JSON反序列化到结构体
		data, err := redis.Bytes(reply, nil)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, v)
	}
	return nil
}

// unwind方法，当用户传入的v是slice则自动转为[]any返回，否则直接返回[]any{v}
func unwind(v any) (list []any) {
	if v == nil {
		return []any{}
	}

	// 使用反射来检查类型
	val := reflect.ValueOf(v)

	// 如果是切片或数组，将其元素展开
	if val.Kind() == reflect.Slice || val.Kind() == reflect.Array {
		length := val.Len()
		list = make([]any, length)
		for i := 0; i < length; i++ {
			list[i] = val.Index(i).Interface()
		}
		return list
	}

	// 如果不是切片，直接包装成单元素切片返回
	return []any{v}
}

type InfoSectionType string

const (
	InfoSectionServer      InfoSectionType = "Server"
	InfoSectionClients     InfoSectionType = "Clients"
	InfoSectionMemory      InfoSectionType = "Memory"
	InfoSectionPersistence InfoSectionType = "Persistence"
	InfoSectionStats       InfoSectionType = "Stats"
	InfoSectionReplication InfoSectionType = "Replication"
	InfoSectionCPU         InfoSectionType = "CPU"
	InfoSectionModules     InfoSectionType = "Modules"
	InfoSectionErrorStats  InfoSectionType = "Errorstats"
	InfoSectionCluster     InfoSectionType = "Cluster"
	InfoSectionKeyspace    InfoSectionType = "Keyspace"
)

// 只解析这些指定的 section
var allowedSections = map[InfoSectionType]bool{
	InfoSectionServer:      true,
	InfoSectionClients:     true,
	InfoSectionMemory:      true,
	InfoSectionPersistence: true,
	InfoSectionStats:       true,
	InfoSectionReplication: true,
	InfoSectionCPU:         true,
	InfoSectionModules:     true,
	InfoSectionErrorStats:  true,
	InfoSectionCluster:     true,
	InfoSectionKeyspace:    true,
}

// scanRedisInfo 解析 Redis INFO 命令返回的字符串
// 返回 map[section]map[key]value 结构
func scanRedisInfo(info string) map[InfoSectionType]map[string]string {
	result := make(map[InfoSectionType]map[string]string)
	var currentSection string
	lines := strings.Split(info, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// 处理 section 头，如 "# Server"
		if strings.HasPrefix(line, "#") {
			sectionName := strings.TrimSpace(strings.TrimPrefix(line, "#"))
			// 如果不在允许的 section 列表中，置空当前 section 以忽略其内容
			if allowedSections[InfoSectionType(sectionName)] {
				currentSection = sectionName
				if _, ok := result[InfoSectionType(currentSection)]; !ok {
					result[InfoSectionType(currentSection)] = make(map[string]string)
				}
			} else {
				currentSection = ""
			}
			continue
		}

		// 忽略不在允许 section 内的键值对
		if currentSection == "" {
			continue
		}

		// 处理 key:value 行，只按第一个冒号分割（兼容 value 中含冒号的情况，如 ip:port）
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}

		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		if key == "" {
			continue
		}

		result[InfoSectionType(currentSection)][key] = value
	}

	return result
}
