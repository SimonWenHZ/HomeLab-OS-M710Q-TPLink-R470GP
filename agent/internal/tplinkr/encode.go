package tplinkr

// The enterprise firmware never receives the login password in clear text. The
// page XORs it against a fixed key, maps each byte through a fixed character
// table, and posts the result. Both constants ship in the device's own
// front-end bundle (web-static/js/su/su.js) on every build, so they are
// protocol constants rather than per-device credentials. The same pair is used
// by the consumer EasyMesh UI, which is why internal/tplinkap carries a copy.
const (
	loginXorKey    = "RDpbLfCPsJZ7fiv"
	loginCharTable = "yLwVl0zKqws7LgKPRQ84Mdt708T1qQ3Ha7xv3H7NyU84p21BriUWBU43odz3iP4rBL3cD" +
		"02KZciXTysVXiV8ngg6vL48rPJyAUw0HurW20xqxv9aYb4M9wK1Ae0wlro510qXeU07kV57fQMc8L6aLg" +
		"MLwygtc0F10a0Dg70TOoouyFhdysuRMO51yY5ZlOZZLEal1h0t9YQW0Ko7oBwmCAhoic4HYbUyVeU3sfQ" +
		"1xtXcPcf1aT303wAQhv66qzW"
)

// encodeLoginPassword reproduces the browser-side password transform. The
// transform is byte oriented; router web passwords are ASCII, and a password
// with multi-byte characters would be rejected by the firmware anyway.
func encodeLoginPassword(pwd string) string {
	const xorSeed = 187
	keyLen := len(loginXorKey)
	tableLen := len(loginCharTable)
	total := len(pwd)
	if keyLen > total {
		total = keyLen
	}
	out := make([]byte, 0, total)
	for i := 0; i < total; i++ {
		a, b := xorSeed, xorSeed
		switch {
		case i >= len(pwd):
			a = int(loginXorKey[i])
		case i >= keyLen:
			b = int(pwd[i])
		default:
			b = int(pwd[i])
			a = int(loginXorKey[i])
		}
		out = append(out, loginCharTable[(a^b)%tableLen])
	}
	return string(out)
}
