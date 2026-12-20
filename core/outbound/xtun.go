package outbound

import (
	"context"
	wgconn "github.com/metacubex/wireguard-go/conn"
	"strings"
)

func (w *WireGuard) StartXTun(ctx context.Context, bind wgconn.Bind) error {
	w.xtunBind = bind
	return w.init(ctx)
}

// Never expose the device configuration, which also contains key material.
func (w *WireGuard) XTunReady() bool {
	d, ok := w.device.(interface{ IpcGet() (string, error) })
	if !ok {
		return false
	}
	data, err := d.IpcGet()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(data, "\n") {
		if value, ok := strings.CutPrefix(line, "last_handshake_time_sec="); ok && value != "0" {
			return true
		}
	}
	return false
}
