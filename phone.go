package main

// Europa inside its own Android app. The app starts this same program and talks to it, so that podcasts,
// radio, videos and friends work on a phone without any computer. Android keeps a few things from programs
// that aren't written for it: which servers know the internet's names, and the phone's own addresses. The app
// writes those down in phone.json, again each time the network changes.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

type phoneFacts struct {
	DNS       []string `json:"dns"`
	Addresses []string `json:"addresses"`
}

var phoneDir string // only set inside the Android app

func inPhone() bool { return phoneDir != "" }

func phoneNow() (f phoneFacts) {
	if b, err := os.ReadFile(filepath.Join(phoneDir, "phone.json")); err == nil {
		json.Unmarshal(b, &f)
	}
	return
}

func beginPhone(dir string) {
	phoneDir = dir
	ownAsset = "" // the app is replaced as a whole, by Android
	os.Setenv("SSL_CERT_DIR", "/apex/com.android.conscrypt/cacerts:/system/etc/security/cacerts")
	var turn atomic.Uint32
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		all := phoneNow().DNS
		err := errors.New("this phone isn't on a network")
		first := int(turn.Add(1) - 1) // each try asks the next one, since one that's silent can't be told from one that's slow
		for i := range all {
			var c net.Conn
			if c, err = (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, network, net.JoinHostPort(all[(first+i)%len(all)], "53")); err == nil {
				return c, nil
			}
		}
		return nil, err
	}}
}

// endWithApp stops this program when the app is gone, which closes the line between them.
func endWithApp(a *App) {
	io.Copy(io.Discard, os.Stdin)
	select {
	case <-a.quit:
	default:
		close(a.quit)
	}
}
