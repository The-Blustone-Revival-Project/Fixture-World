// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type Identity struct {
	Clock       *activityClock     `json:"-"`
	Country     string             `json:"-"`
	NPCProfiles bool               `json:"-"`
	VIP         *uint32            `json:"-"`
	PeerVIP     map[uint32]uint32  `json:"-"`
	Peers       map[uint32]*Player `json:"-"`
	Offer       *offerView         `json:"offer"`
	WelcomeFuel *bool              `json:"welcome_fuel_claimed"`
	Friends     []uint32           `json:"accepted_ids"`
	Valid       bool               `json:"valid"`
	PVID        uint32             `json:"pvid"`
	Name        string             `json:"display_name"`
	Profile     string             `json:"profile_url"`
}
type privateContacts struct{}
type privateMail struct{}
type privateOffer struct{}
type Validate func(context.Context, uint32, string) (Identity, error)

var unavailable = errors.New("validation unavailable")

func Validator(dir string) (Validate, error) {
	client, err := worldClient(dir)
	if err != nil {
		return nil, err
	}
	return authority(client), nil
}
func worldClient(dir string) (*http.Client, error) {
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "world.crt"), filepath.Join(dir, "world.key"))
	if err != nil {
		return nil, err
	}
	ca, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		return nil, unavailable
	}
	client := &http.Client{
		Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{pair},
			MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.SecP384r1MLKEM1024}}},
	}
	return client, nil
}

func authority(client *http.Client) Validate {
	return func(ctx context.Context, id uint32, otp string) (Identity, error) {
		payload, _ := json.Marshal(map[string]any{"pvid": id, "otp": otp})
		req, err := http.NewRequestWithContext(ctx, "POST", "https://accounts:8091/internal/fixture/v1/resolve-player-context", bytes.NewReader(payload))
		if err != nil {
			return Identity{}, unavailable
		}
		req.Header.Set("Content-Type", "application/json")
		withFriends := ctx.Value(privateContacts{}) == true
		withMail := ctx.Value(privateMail{}) == true
		offer, _ := ctx.Value(privateOffer{}).(string)
		if offer != "" {
			req.Header.Set("X-Fixture-Offer", offer)
		}
		if withMail {
			req.Header.Set("X-Fixture-Mail", "welcome")
		}
		if withFriends {
			req.Header.Set("X-Fixture-Contacts", "accepted")
		}
		resp, err := client.Do(req)
		if err != nil {
			return Identity{}, unavailable
		}
		defer resp.Body.Close()
		if resp.StatusCode == 401 {
			return Identity{}, nil
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 16385))
		var result Identity
		if err != nil || resp.StatusCode != 200 || len(body) > 16384 || json.Unmarshal(body, &result) != nil || !result.Valid || result.PVID != id || result.Name == "" {
			return Identity{}, unavailable
		}
		if withFriends && result.Friends == nil || withMail && result.WelcomeFuel == nil || offer != "" && result.Offer == nil {
			return Identity{}, unavailable
		}
		return result, nil
	}
}
