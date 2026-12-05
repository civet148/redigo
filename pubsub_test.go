package redigo

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

const redigoPubSubChannel = "redigoPubSubChannel"

func TestRedigo_PubSub(t *testing.T) {
	rediscli := NewClient(opts...)

	sub, err := rediscli.Subscribe(redigoPubSubChannel)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()

	_, err = rediscli.Publish(redigoPubSubChannel, "hello")
	if err != nil {
		t.Fatal(err)
	}

	message, err := sub.ReceiveWithTimeout(3 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, redigoPubSubChannel, message.Channel)
	assert.Equal(t, "", message.Pattern)
	assert.Equal(t, "hello", message.String())

	psub, err := rediscli.PSubscribe("redigoPubSub*")
	if err != nil {
		t.Fatal(err)
	}
	defer psub.Close()

	user := &User{ID: 10010, Name: "liantong"}
	_, err = rediscli.Publish(redigoPubSubChannel, user)
	if err != nil {
		t.Fatal(err)
	}

	message, err = psub.ReceiveWithTimeout(3 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, redigoPubSubChannel, message.Channel)
	assert.Equal(t, "redigoPubSub*", message.Pattern)

	var user2 User
	err = message.Unmarshal(&user2)
	if err != nil {
		t.Fatal(err)
	}
	assert.Equal(t, *user, user2)
}
