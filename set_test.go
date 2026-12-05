package redigo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	redigoSetKey  = "redigoSetKey"
	redigoSetKey2 = "redigoSetKey2"
)

func TestRedigo_SetCommands(t *testing.T) {
	rediscli := NewClient(opts...)
	_, _ = rediscli.Del(redigoSetKey)
	_, _ = rediscli.Del(redigoSetKey2)
	defer rediscli.Del(redigoSetKey)
	defer rediscli.Del(redigoSetKey2)

	n, err := rediscli.SetAdd(redigoSetKey, []string{"a", "b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(3), n)

	n, err = rediscli.SetAdd(redigoSetKey, "d")
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(1), n)

	ok, err := rediscli.SetIsMember(redigoSetKey, "a")
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)

	ok, err = rediscli.SetIsMember(redigoSetKey, "z")
	if err != nil {
		t.Fatal(err)
	}
	assert.False(t, ok)

	n, err = rediscli.SetCard(redigoSetKey)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(4), n)

	var members []string
	err = rediscli.SetMembers(redigoSetKey, &members)
	if err != nil {
		t.Fatal(err)
	}
	assert.ElementsMatch(t, []string{"a", "b", "c", "d"}, members)

	n, err = rediscli.SetRem(redigoSetKey, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(2), n)

	ok, err = rediscli.SetMove(redigoSetKey, redigoSetKey2, "c")
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, ok)

	n, err = rediscli.SetAdd(redigoSetKey2, []string{"d", "e"})
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, int64(2), n)

	var inter []string
	err = rediscli.SetInter([]string{redigoSetKey, redigoSetKey2}, &inter)
	if err != nil {
		t.Fatal(err)
	}
	assert.ElementsMatch(t, []string{"d"}, inter)

	var diff []string
	err = rediscli.SetDiff([]string{redigoSetKey2, redigoSetKey}, &diff)
	if err != nil {
		t.Fatal(err)
	}
	assert.ElementsMatch(t, []string{"c", "e"}, diff)

	var union []string
	err = rediscli.SetUnion([]string{redigoSetKey, redigoSetKey2}, &union)
	if err != nil {
		t.Fatal(err)
	}
	assert.ElementsMatch(t, []string{"c", "d", "e"}, union)

	var popped []string
	err = rediscli.SetPop(redigoSetKey2, 1, &popped)
	if err != nil {
		t.Fatal(err)
	}
	assert.Len(t, popped, 1)

	var one string
	err = rediscli.SetPop(redigoSetKey2, 0, &one)
	if err != nil {
		t.Fatal(err)
	}
	assert.NotEmpty(t, one)
}
