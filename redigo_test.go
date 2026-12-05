package redigo

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

const (
	expireSeconds = 30 * time.Second
	redisAddress  = "127.0.0.1:6379,127.0.0.1:6380"
	redisPassword = "123456"
)
const (
	redigoNotFoundKey   = "redigoNotFoundKey"
	redigoSetJsonKey    = "redigoSetJsonKey"
	redigoSetIntKey     = "redigoSetIntKey"
	redigoDelKey        = "redigoDelTestKey"
	redigoListKey       = "redigoListKey"
	redigoIncrKey       = "redigoIncrKey"
	redigoIncrStringKey = "redigoIncrStringKey"
)

type User struct {
	ID   int32
	Name string
}

var opts = []Option{
	WithAddress(redisAddress),
	WithPassword(redisPassword),
}

func TestRedigo_Set(t *testing.T) {
	users := []*User{
		{
			ID:   10086,
			Name: "dianxin",
		},
		{
			ID:   10010,
			Name: "liantong",
		},
	}
	rediscli := NewClient(opts...)
	var id string
	ok, err := rediscli.Get(redigoNotFoundKey, &id)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Logf("Get key [%s] not found", redigoNotFoundKey)
	}

	err = rediscli.Set(redigoSetJsonKey, &users, WithEX(expireSeconds), WithNX())
	if err != nil {
		t.Fatalf("Set key [%s] error: %s", redigoSetJsonKey, err)
	}
	t.Logf("Set key [%s] ok", redigoSetJsonKey)

	var users2 []User
	ok, err = rediscli.Get(redigoSetJsonKey, &users2)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("Get key [%s] not found", redigoSetJsonKey)
	}
	t.Logf("GET key [%v] value %+v", redigoSetJsonKey, users2)

	var ttl int64
	ttl, err = rediscli.TTL(redigoSetJsonKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("TTL key [%s] return [%v]", redigoSetJsonKey, ttl)

	err = rediscli.Set(redigoSetIntKey, uint64(592609353484206164), WithEX(expireSeconds))
	if err != nil {
		t.Fatal(err)
	}

	var idstr string
	ok, err = rediscli.Get(redigoSetIntKey, &idstr)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("Get key [%s] not found", redigoSetIntKey)
	}
	t.Logf("GET key [%v] value [%+v]", redigoSetIntKey, idstr)
}

func TestRedigo_Del(t *testing.T) {
	// First, set a key to ensure it exists
	rediscli := NewClient(opts...)
	testValue := "test_value_for_deletion"
	err := rediscli.Set(redigoDelKey, testValue, WithEX(expireSeconds))
	if err != nil {
		t.Fatal(err)
	}

	var ttl int64
	ttl, err = rediscli.TTL(redigoDelKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("key %s TTL %v", redigoDelKey, ttl)
	// Now delete the key
	var ret int64
	ret, err = rediscli.Del(redigoDelKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("delete return %v", ret)

	// Verify the key is deleted by trying to get it
	var ok bool
	var v string
	ok, err = rediscli.Get(redigoDelKey, &v)
	if err != nil {
		t.Fatal("got error when getting deleted key")
	}
	if !ok {
		t.Logf("DEL key [%v] successful", redigoDelKey)
	} else {
		t.Fatalf("DEL key [%s] found, not expected", redigoDelKey)
	}
}

func TestRedigo_IncrDecr(t *testing.T) {
	// First, set a key to ensure it exists
	rediscli := NewClient(opts...)
	testValue := 100
	err := rediscli.Set(redigoIncrKey, testValue, WithEX(expireSeconds))
	if err != nil {
		t.Fatal(err)
	}
	var ret int64
	ret, err = rediscli.Incr(redigoIncrKey, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Incr 1 return %v", ret)
	ret, err = rediscli.Decr(redigoIncrKey, 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Decr 10 return %v", ret)
	err = rediscli.Set(redigoIncrStringKey, "abcdefg", WithEX(expireSeconds))
	if err != nil {
		t.Fatal(err)
	}
	ret, err = rediscli.Incr(redigoIncrStringKey, 1)
	if err == nil {
		t.Fatalf("Key [%s] incr should return error", redigoIncrStringKey)
	}
	t.Logf("Incr 1 to string error: %s", err.Error())
}

func TestRedigo_List(t *testing.T) {
	var err error
	rediscli := NewClient(opts...)
	_, err = rediscli.ListPush(redigoListKey, []string{"1", "3", "5", "7"})
	if err != nil {
		t.Fatal(err)
	}

	var listNumber []int
	err = rediscli.ListRange(redigoListKey, 0, -1, &listNumber)
	if err != nil {
		t.Fatal(err)
	}
	var n int64
	n, err = rediscli.ListLen(redigoListKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("list count %v range %+v", n, listNumber)

	var listString []string
	err = rediscli.ListPop(redigoListKey, int(n), &listString, WithRright())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("list pop %+v", listString)
}

func TestUnwind(t *testing.T) {
	// 测试普通值
	assert.Equal(t, []any{42}, unwind(42))
	assert.Equal(t, []any{"hello"}, unwind("hello"))
	assert.Equal(t, []any{3.14}, unwind(3.14))

	// 测试nil
	assert.Equal(t, []any{}, unwind(nil))

	// 测试切片
	assert.Equal(t, []any{1, 2, 3}, unwind([]int{1, 2, 3}))
	assert.Equal(t, []any{"a", "b", "c"}, unwind([]string{"a", "b", "c"}))

	// 测试空切片
	assert.Equal(t, []any{}, unwind([]int{}))
	assert.Equal(t, []any{}, unwind([]string{}))

	// 测试数组
	assert.Equal(t, []any{1, 2, 3}, unwind([3]int{1, 2, 3}))

	// 测试混合类型切片
	mixed := []any{1, "hello", 3.14, true}
	assert.Equal(t, mixed, unwind(mixed))
}

func TestRedigo_Info(t *testing.T) {
	rediscli := NewClient(opts...)
	info, err := rediscli.Info()
	if err != nil {
		t.Fatal(err)
	}
	t.Log(info)
}
