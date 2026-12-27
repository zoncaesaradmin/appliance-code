package payments

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"strings"

	"github.com/liyue201/goqr"
	"github.com/skip2/go-qrcode"
)

func QRCode(o Option) ([]byte, error) { return qrcode.Encode(UPIURI(o, nil), qrcode.Medium, 320) }

func ReadQR(data []byte) (string, string, error) {
	if len(data) == 0 || len(data) > MaxEvidence {
		return "", "", ErrInvalid
	}
	config, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || config.Width > 2048 || config.Height > 2048 || config.Width <= 0 || config.Height <= 0 {
		return "", "", ErrInvalid
	}
	img, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return "", "", ErrInvalid
	}
	codes, e := goqr.Recognize(img)
	if e != nil || len(codes) != 1 {
		return "", "", ErrInvalid
	}
	u, e := url.Parse(string(codes[0].Payload))
	if e != nil || u.Scheme != "upi" || u.Host != "pay" {
		return "", "", ErrInvalid
	}
	q := u.Query()
	upi := strings.ToLower(q.Get("pa"))
	name := strings.TrimSpace(q.Get("pn"))
	if !upiPattern.MatchString(upi) || !validText(name, 100) {
		return "", "", ErrInvalid
	}
	return upi, name, nil
}
