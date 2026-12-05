package redigo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const redigoHashKey = "redigoHashKey"

type hashProfile struct {
	Name string `redis:"name"`
	Age  int    `redis:"age"`
}

func TestRedigo_Hash(t *testing.T) {
	rediscli := NewClient(opts...)
	_, _ = rediscli.Del(redigoHashKey)
	defer rediscli.Del(redigoHashKey)

	n, err := rediscli.HashMSet(redigoHashKey, map[string]any{
		"name": "alice",
		"age":  18,
	})
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(2), n)

	var name string
	ok, err := rediscli.HashGet(redigoHashKey, "name", &name)
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)
	assert.Equal(t, "alice", name)

	ok, err = rediscli.HashGet(redigoHashKey, "not_exists", &name)
	if err != nil {
		t.Fatal(err)
	}
	assert.False(t, ok)

	var values map[string]string
	err = rediscli.HashGetAll(redigoHashKey, &values)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, "alice", values["name"])
	assert.Equal(t, "18", values["age"])

	var profile hashProfile
	err = rediscli.HashGetAll(redigoHashKey, &profile)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, hashProfile{Name: "alice", Age: 18}, profile)

	var keys []string
	err = rediscli.HashKeys(redigoHashKey, &keys)
	if err != nil {
		t.Fatal(err)
	}
	assert.ElementsMatch(t, []string{"name", "age"}, keys)

	var vals []string
	err = rediscli.HashValues(redigoHashKey, &vals)
	if err != nil {
		t.Fatal(err)
	}
	assert.ElementsMatch(t, []string{"alice", "18"}, vals)

	n, err = rediscli.HashLen(redigoHashKey)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(2), n)

	ok, err = rediscli.HashExists(redigoHashKey, "name")
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)

	age, err := rediscli.HashIncrBy(redigoHashKey, "age", 2)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(20), age)

	ageFloat, err := rediscli.HashIncrByFloat(redigoHashKey, "age", 0.5)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, 20.5, ageFloat)

	n, err = rediscli.HashSet(redigoHashKey, "name", "bob")
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(0), n)

	ok, err = rediscli.HashSetNX(redigoHashKey, "name", "carol")
	if err != nil {
		t.Fatal(err)
	}
	assert.False(t, ok)

	ok, err = rediscli.HashSetNX(redigoHashKey, "nickname", "bobby")
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)

	user := &User{ID: 10086, Name: "dianxin"}
	n, err = rediscli.HashSet(redigoHashKey, "user", user)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(1), n)

	var user2 User
	ok, err = rediscli.HashGet(redigoHashKey, "user", &user2)
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)
	assert.Equal(t, *user, user2)

	n, err = rediscli.HashDel(redigoHashKey, "age", "user")
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(2), n)
}
