package redigo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const redigoZSetKey = "redigoZSetKey"

func TestRedigo_ZSetCommands(t *testing.T) {
	rediscli := NewClient(opts...)
	_, _ = rediscli.Del(redigoZSetKey)
	defer rediscli.Del(redigoZSetKey)

	n, err := rediscli.ZSetAdd(redigoZSetKey, 1.5, "one")
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(1), n)

	n, err = rediscli.ZSetAdd(redigoZSetKey, 2.5, "two")
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(1), n)

	n, err = rediscli.ZSetAdd(redigoZSetKey, 3, "three")
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(1), n)

	n, err = rediscli.ZSetCard(redigoZSetKey)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(3), n)

	score, ok, err := rediscli.ZSetScore(redigoZSetKey, "two")
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)
	assert.Equal(t, 2.5, score)

	_, ok, err = rediscli.ZSetScore(redigoZSetKey, "not_exists")
	if err != nil {
		t.Fatal(err)
	}
	assert.False(t, ok)

	var members []string
	err = rediscli.ZSetRange(redigoZSetKey, 0, -1, &members)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, []string{"one", "two", "three"}, members)

	members = nil
	err = rediscli.ZSetRevRange(redigoZSetKey, 0, -1, &members)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, []string{"three", "two", "one"}, members)

	var pairs []ZSetMember
	err = rediscli.ZSetRangeWithScores(redigoZSetKey, 0, -1, &pairs)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, []ZSetMember{
		{Member: "one", Score: 1.5},
		{Member: "two", Score: 2.5},
		{Member: "three", Score: 3},
	}, pairs)

	scoreMap := map[string]float64{}
	err = rediscli.ZSetRevRangeWithScores(redigoZSetKey, 0, -1, &scoreMap)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, map[string]float64{"one": 1.5, "two": 2.5, "three": 3}, scoreMap)

	rank, ok, err := rediscli.ZSetRank(redigoZSetKey, "two")
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)
	assert.Equal(t, int64(1), rank)

	rank, ok, err = rediscli.ZSetRevRank(redigoZSetKey, "two")
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)
	assert.Equal(t, int64(1), rank)

	_, ok, err = rediscli.ZSetRank(redigoZSetKey, "not_exists")
	if err != nil {
		t.Fatal(err)
	}
	assert.False(t, ok)

	n, err = rediscli.ZSetAddMulti(redigoZSetKey, map[string]float64{
		"four": 4,
		"five": 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(2), n)

	members = nil
	err = rediscli.ZSetRangeByScore(redigoZSetKey, "-inf", "+inf", &members)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, []string{"one", "two", "three", "four", "five"}, members)

	members = nil
	err = rediscli.ZSetRevRangeByScore(redigoZSetKey, "+inf", "-inf", &members)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, []string{"five", "four", "three", "two", "one"}, members)

	n, err = rediscli.ZSetAdd(redigoZSetKey, 100, "one", WithZSetNX())
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(0), n)
	score, ok, err = rediscli.ZSetScore(redigoZSetKey, "one")
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)
	assert.Equal(t, 1.5, score)

	n, err = rediscli.ZSetAdd(redigoZSetKey, 100, "six", WithZSetXX())
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(0), n)

	score, err = rediscli.ZSetIncrBy(redigoZSetKey, 1, "one")
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, 2.5, score)

	n, err = rediscli.ZSetRem(redigoZSetKey, []string{"four", "five"})
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(2), n)
}
