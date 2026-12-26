package media

import (
	"net"

	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
)

// denyNet enveloppe stdnet.Net mais refuse toute creation de socket
// (UDP/TCP, bind ou dial). Utilise par Options.NoNetwork pour les tests :
// aucun socket n'est ouvert, donc aucune invite du pare-feu Windows/UAC.
type denyNet struct {
	transport.Net
}

func newDenyNet() (transport.Net, error) {
	base, err := stdnet.NewNet()
	if err != nil {
		return nil, err
	}
	return &denyNet{Net: base}, nil
}

func (*denyNet) ListenPacket(string, string) (net.PacketConn, error) {
	return nil, transport.ErrNotSupported
}

func (*denyNet) ListenUDP(string, *net.UDPAddr) (transport.UDPConn, error) {
	return nil, transport.ErrNotSupported
}

func (*denyNet) ListenTCP(string, *net.TCPAddr) (transport.TCPListener, error) {
	return nil, transport.ErrNotSupported
}

func (*denyNet) Dial(string, string) (net.Conn, error) {
	return nil, transport.ErrNotSupported
}

func (*denyNet) DialUDP(string, *net.UDPAddr, *net.UDPAddr) (transport.UDPConn, error) {
	return nil, transport.ErrNotSupported
}

func (*denyNet) DialTCP(string, *net.TCPAddr, *net.TCPAddr) (transport.TCPConn, error) {
	return nil, transport.ErrNotSupported
}
