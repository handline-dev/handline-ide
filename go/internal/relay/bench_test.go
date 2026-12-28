package relay

import "testing"

// BenchmarkHandshake is the cost of one session's handshake at both ends, the key exchange and the ML-KEM encapsulation included.
func BenchmarkHandshake(b *testing.B) {
	li, _ := NewKeypair()
	di, _ := NewKeypair()
	l, d := &Endpoint{key: li}, &Endpoint{key: di}
	ek := li.Kem.EncapsulationKey().Bytes()
	for b.Loop() {
		a := &attempt{key: li.Public}
		m1, err := a.hello(d, 1, ek)
		if err != nil {
			b.Fatal(err)
		}
		rh, _ := l.handshake(nil, nil)
		ct, _, _, _ := rh.ReadMessage(nil, m1[5:])
		psk, _ := li.Kem.Decapsulate(ct)
		_ = rh.SetPresharedKey(psk)
		m2, _, _, _ := rh.WriteMessage(nil, nil)
		if _, _, _, err := a.hs.ReadMessage(nil, m2); err != nil {
			b.Fatal(err)
		}
	}
}
