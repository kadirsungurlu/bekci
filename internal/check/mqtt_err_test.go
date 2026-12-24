package check

import (
	"context"
	"fmt"
	"io"
	"strings"
	"syscall"
	"testing"

	"github.com/eclipse/paho.mqtt.golang/packets"
)

func TestMqttConnErr(t *testing.T) {
	ag := func(err error) error { return fmt.Errorf("%w : %w", packets.ErrorNetworkError, err) }
	for _, c := range []struct {
		err  error
		want string
	}{
		{packets.ErrorRefusedNotAuthorised, "Broker girişi reddetti"},
		{packets.ErrorRefusedBadUsernameOrPassword, "Broker girişi reddetti"},
		{ag(syscall.ECONNREFUSED), "Bağlanılamadı: Bağlantı reddedildi"},
		{ag(io.EOF), "Bağlanılamadı: sunucu yanıt vermeden"},
		{ag(fmt.Errorf("x y")), "Bağlanılamadı: x y"},
	} {
		if got := mqttConnErr(context.Background(), c.err); !strings.HasPrefix(got, c.want) {
			t.Errorf("%v: %q", c.err, got)
		}
	}
}
