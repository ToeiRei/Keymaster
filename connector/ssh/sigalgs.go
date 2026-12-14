// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file asks a target which public key algorithms it accepts for user
// authentication. The answer is the server-sig-algs extension of RFC 8308,
// which any SSH server may send right after the key exchange.
// golang.org/x/crypto/ssh reads the extension but does not hand it out, so the
// probe speaks the few messages up to that point itself: the version exchange,
// one key exchange and the request for the authentication service. It never
// authenticates and carries no secret.
package ssh

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"
	"math/big"
	"net"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// sigAlgsProbe is the seam the server-sig-algs probe goes through, so tests
// can answer for a target without a network.
var sigAlgsProbe = probeServerSigAlgs

// The limits a target's answers are held to. Nothing a target sends before it
// is authenticated may make the probe allocate more than this.
const (
	sigAlgsMaxPacket   = 64 * 1024
	sigAlgsMaxPreamble = 64
	sigAlgsMaxNames    = 256
	sigAlgsProbeIdent  = "SSH-2.0-Keymaster"
)

// The message numbers of RFC 4253 and RFC 8308 the probe deals with.
const (
	sigAlgsMsgDisconnect    = 1
	sigAlgsMsgIgnore        = 2
	sigAlgsMsgUnimplemented = 3
	sigAlgsMsgDebug         = 4
	sigAlgsMsgExtInfo       = 7
	sigAlgsMsgNewKeys       = 21
)

// The messages of the handshake, in the encoding of [ssh.Marshal].
type (
	sigAlgsKexInit struct {
		Cookie                  [16]byte `sshtype:"20"`
		KexAlgos                []string
		ServerHostKeyAlgos      []string
		CiphersClientServer     []string
		CiphersServerClient     []string
		MACsClientServer        []string
		MACsServerClient        []string
		CompressionClientServer []string
		CompressionServerClient []string
		LanguagesClientServer   []string
		LanguagesServerClient   []string
		FirstKexFollows         bool
		Reserved                uint32
	}
	sigAlgsECDHInit struct {
		ClientPubKey []byte `sshtype:"30"`
	}
	sigAlgsECDHReply struct {
		HostKey         []byte `sshtype:"31"`
		EphemeralPubKey []byte
		Signature       []byte
	}
	sigAlgsServiceRequest struct {
		Service string `sshtype:"5"`
	}
	sigAlgsExtInfo struct {
		NumExtensions uint32 `sshtype:"7"`
		Payload       []byte `ssh:"rest"`
	}
	sigAlgsExtension struct {
		Name  string
		Value []byte
		Rest  []byte `ssh:"rest"`
	}
)

// sigAlgsKex maps the key exchanges the probe offers to their curve. All of
// them hash with SHA-256.
var sigAlgsKex = []struct {
	name  string
	curve func() ecdh.Curve
}{
	{"curve25519-sha256", ecdh.X25519},
	{"curve25519-sha256@libssh.org", ecdh.X25519},
	{"ecdh-sha2-nistp256", ecdh.P256},
}

// sigAlgsCiphers are the ciphers the probe offers, all from the standard
// library. The CTR ones are paired with hmac-sha2-256.
var sigAlgsCiphers = []struct {
	name   string
	keyLen int
	gcm    bool
}{
	{"aes256-gcm@openssh.com", 32, true},
	{"aes128-gcm@openssh.com", 16, true},
	{"aes256-ctr", 32, false},
	{"aes128-ctr", 16, false},
}

const sigAlgsMAC = "hmac-sha2-256"

// sigAlgsCipher protects the packets of one direction once the keys are in
// place.
type sigAlgsCipher interface {
	read(r io.Reader, seq uint32) ([]byte, error)
	write(w io.Writer, seq uint32, payload []byte) error
}

// sigAlgsConn is the probe's side of a connection.
type sigAlgsConn struct {
	r                *bufio.Reader
	w                io.Writer
	recvSeq, sendSeq uint32
	in, out          sigAlgsCipher
}

// probeServerSigAlgs returns the public key algorithms the target at addr
// says it accepts for user authentication, or nil if it does not say. The
// target has to present hostKey and prove it owns it; a list from anyone else
// is not returned. An error means the question could not be asked, which says
// nothing about the target's algorithms.
func probeServerSigAlgs(addr string, hostKey ssh.PublicKey, timeout time.Duration) ([]string, error) {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close() //nolint:errcheck // throwaway probe connection
	_ = conn.SetDeadline(time.Now().Add(timeout))
	return readServerSigAlgs(conn, hostKey)
}

// readServerSigAlgs runs the probe over an established connection.
func readServerSigAlgs(rw io.ReadWriter, hostKey ssh.PublicKey) ([]string, error) {
	c := &sigAlgsConn{r: bufio.NewReader(rw), w: rw}

	if _, err := io.WriteString(c.w, sigAlgsProbeIdent+"\r\n"); err != nil {
		return nil, err
	}
	serverIdent, err := c.readIdent()
	if err != nil {
		return nil, err
	}

	clientInit := sigAlgsKexInit{
		ServerHostKeyAlgos:      sigAlgsHostKeyAlgorithms(hostKey),
		MACsClientServer:        []string{sigAlgsMAC},
		MACsServerClient:        []string{sigAlgsMAC},
		CompressionClientServer: []string{"none"},
		CompressionServerClient: []string{"none"},
	}
	for _, kex := range sigAlgsKex {
		clientInit.KexAlgos = append(clientInit.KexAlgos, kex.name)
	}
	// RFC 8308 section 2.1: this is what asks the server for its extensions.
	clientInit.KexAlgos = append(clientInit.KexAlgos, "ext-info-c")
	for _, candidate := range sigAlgsCiphers {
		clientInit.CiphersClientServer = append(clientInit.CiphersClientServer, candidate.name)
		clientInit.CiphersServerClient = append(clientInit.CiphersServerClient, candidate.name)
	}
	if _, err := rand.Read(clientInit.Cookie[:]); err != nil {
		return nil, err
	}
	clientInitPayload := ssh.Marshal(&clientInit)
	if err := c.write(clientInitPayload); err != nil {
		return nil, err
	}

	serverInitPayload, err := c.read()
	if err != nil {
		return nil, err
	}
	var serverInit sigAlgsKexInit
	if err := ssh.Unmarshal(serverInitPayload, &serverInit); err != nil {
		return nil, err
	}
	kexName := sigAlgsFirstCommon(clientInit.KexAlgos[:len(sigAlgsKex)], serverInit.KexAlgos)
	hostKeyAlgo := sigAlgsFirstCommon(clientInit.ServerHostKeyAlgos, serverInit.ServerHostKeyAlgos)
	cipherOut := sigAlgsFirstCommon(clientInit.CiphersClientServer, serverInit.CiphersClientServer)
	cipherIn := sigAlgsFirstCommon(clientInit.CiphersServerClient, serverInit.CiphersServerClient)
	if kexName == "" || hostKeyAlgo == "" || cipherOut == "" || cipherIn == "" {
		return nil, errors.New("server-sig-algs probe: no common algorithms")
	}
	for _, direction := range []struct {
		name string
		macs []string
	}{{cipherOut, serverInit.MACsClientServer}, {cipherIn, serverInit.MACsServerClient}} {
		// AES-GCM brings its own integrity check, so no MAC is negotiated for it.
		if !strings.Contains(direction.name, "gcm") && !slices.Contains(direction.macs, sigAlgsMAC) {
			return nil, errors.New("server-sig-algs probe: no common MAC")
		}
	}
	// RFC 4253 section 7: a server that guessed the algorithms wrong has
	// already sent a key exchange packet that has to be dropped.
	if serverInit.FirstKexFollows && (len(serverInit.KexAlgos) == 0 || len(serverInit.ServerHostKeyAlgos) == 0 ||
		serverInit.KexAlgos[0] != kexName || serverInit.ServerHostKeyAlgos[0] != hostKeyAlgo) {
		if _, err := c.read(); err != nil {
			return nil, err
		}
	}

	var curve ecdh.Curve
	for _, kex := range sigAlgsKex {
		if kex.name == kexName {
			curve = kex.curve()
		}
	}
	private, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	clientPub := private.PublicKey().Bytes()
	if err := c.write(ssh.Marshal(&sigAlgsECDHInit{ClientPubKey: clientPub})); err != nil {
		return nil, err
	}
	replyPayload, err := c.read()
	if err != nil {
		return nil, err
	}
	var reply sigAlgsECDHReply
	if err := ssh.Unmarshal(replyPayload, &reply); err != nil {
		return nil, err
	}
	serverPub, err := curve.NewPublicKey(reply.EphemeralPubKey)
	if err != nil {
		return nil, err
	}
	shared, err := private.ECDH(serverPub)
	if err != nil {
		return nil, err
	}
	secret := ssh.Marshal(struct{ K *big.Int }{new(big.Int).SetBytes(shared)})

	// The exchange hash of RFC 5656 section 4 and RFC 8731 section 3.1.
	h := sha256.New()
	for _, field := range [][]byte{[]byte(sigAlgsProbeIdent), serverIdent, clientInitPayload, serverInitPayload, reply.HostKey, clientPub, reply.EphemeralPubKey} {
		_ = binary.Write(h, binary.BigEndian, uint32(len(field)))
		h.Write(field)
	}
	h.Write(secret)
	exchangeHash := h.Sum(nil)

	// Only the pinned host may answer: its list decides whether a rotation is
	// refused.
	presented, err := ssh.ParsePublicKey(reply.HostKey)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(presented.Marshal(), hostKey.Marshal()) {
		return nil, errors.New("server-sig-algs probe: the target presented another host key")
	}
	var signature ssh.Signature
	if err := ssh.Unmarshal(reply.Signature, &signature); err != nil {
		return nil, err
	}
	if err := presented.Verify(exchangeHash, &signature); err != nil {
		return nil, err
	}

	if err := c.write([]byte{sigAlgsMsgNewKeys}); err != nil {
		return nil, err
	}
	if payload, err := c.read(); err != nil {
		return nil, err
	} else if payload[0] != sigAlgsMsgNewKeys {
		return nil, fmt.Errorf("server-sig-algs probe: unexpected message %d", payload[0])
	}
	derive := func(tag byte, n int) []byte { return sigAlgsDeriveKey(secret, exchangeHash, tag, n) }
	if c.out, err = newSigAlgsCipher(cipherOut, derive, 'A', 'C', 'E'); err != nil {
		return nil, err
	}
	if c.in, err = newSigAlgsCipher(cipherIn, derive, 'B', 'D', 'F'); err != nil {
		return nil, err
	}

	// A server sends the extensions right after its NEWKEYS without being
	// asked. One that sends none stays silent until the client moves, so ask
	// for the authentication service: whatever answers that request shows
	// there was nothing before it.
	if err := c.write(ssh.Marshal(&sigAlgsServiceRequest{Service: "ssh-userauth"})); err != nil {
		return nil, err
	}
	payload, err := c.read()
	if err != nil {
		return nil, err
	}
	if payload[0] != sigAlgsMsgExtInfo {
		return nil, nil
	}
	return parseServerSigAlgs(payload)
}

// parseServerSigAlgs returns the names in the server-sig-algs extension of an
// SSH_MSG_EXT_INFO packet, or nil if the packet does not carry one.
func parseServerSigAlgs(payload []byte) ([]string, error) {
	var info sigAlgsExtInfo
	if err := ssh.Unmarshal(payload, &info); err != nil {
		return nil, err
	}
	rest := info.Payload
	for i := uint32(0); i < info.NumExtensions && len(rest) > 0; i++ {
		var ext sigAlgsExtension
		if err := ssh.Unmarshal(rest, &ext); err != nil {
			return nil, err
		}
		rest = ext.Rest
		if ext.Name != "server-sig-algs" {
			continue
		}
		var names []string
		for name := range strings.SplitSeq(string(ext.Value), ",") {
			if name = cleanKeyType(name); name != "" && !slices.Contains(names, name) && len(names) < sigAlgsMaxNames {
				names = append(names, name)
			}
		}
		return names, nil
	}
	return nil, nil
}

// listsKeyType tells whether a server-sig-algs list settles if the target
// accepts wanted. RFC 8308 section 3.1 warns of early implementations that do
// not name everything they accept, so a list settles nothing if it names RSA
// signatures only, or if it leaves out the algorithm the current login just
// succeeded with. authenticatedWith is empty if that algorithm is not known.
func listsKeyType(algs []string, authenticatedWith, wanted string) (settled, accepted bool) {
	rsaOnly := !slices.ContainsFunc(algs, func(algo string) bool {
		return algo != ssh.KeyAlgoRSASHA256 && algo != ssh.KeyAlgoRSASHA512
	})
	if rsaOnly {
		return false, false
	}
	listed := func(keyAlgorithm string) bool {
		return slices.ContainsFunc(sigAlgsFor(keyAlgorithm), func(algo string) bool { return slices.Contains(algs, algo) })
	}
	if authenticatedWith != "" && !listed(authenticatedWith) {
		return false, false
	}
	return true, listed(wanted)
}

// sigAlgsFor returns the names a server-sig-algs list may give a key of type
// keyAlgorithm under: an RSA key is listed under the signature algorithms it
// can be used with, every other key under its own type.
func sigAlgsFor(keyAlgorithm string) []string {
	if keyAlgorithm == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSA, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512}
	}
	return []string{keyAlgorithm}
}

// sigAlgsHostKeyAlgorithms returns the host key algorithms that make a target
// present key.
func sigAlgsHostKeyAlgorithms(key ssh.PublicKey) []string {
	if key.Type() == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{key.Type()}
}

// sigAlgsFirstCommon returns the first of ours the server also names, which
// is how RFC 4253 section 7.1 picks an algorithm.
func sigAlgsFirstCommon(ours, theirs []string) string {
	for _, name := range ours {
		if slices.Contains(theirs, name) {
			return name
		}
	}
	return ""
}

// sigAlgsDeriveKey derives n bytes of key material as RFC 4253 section 7.2
// describes. The session identifier of a first key exchange is its hash.
func sigAlgsDeriveKey(secret, exchangeHash []byte, tag byte, n int) []byte {
	h := sha256.New()
	h.Write(secret)
	h.Write(exchangeHash)
	h.Write([]byte{tag})
	h.Write(exchangeHash)
	key := h.Sum(nil)
	for len(key) < n {
		h.Reset()
		h.Write(secret)
		h.Write(exchangeHash)
		h.Write(key)
		key = h.Sum(key)
	}
	return key[:n]
}

// newSigAlgsCipher sets up one direction with the keys behind the three tags
// of RFC 4253 section 7.2: initial IV, encryption key and integrity key.
func newSigAlgsCipher(name string, derive func(tag byte, n int) []byte, ivTag, keyTag, macTag byte) (sigAlgsCipher, error) {
	for _, candidate := range sigAlgsCiphers {
		if candidate.name != name {
			continue
		}
		block, err := aes.NewCipher(derive(keyTag, candidate.keyLen))
		if err != nil {
			return nil, err
		}
		if candidate.gcm {
			aead, err := cipher.NewGCM(block)
			if err != nil {
				return nil, err
			}
			return &sigAlgsGCM{aead: aead, iv: derive(ivTag, aead.NonceSize())}, nil
		}
		return &sigAlgsCTR{
			stream: cipher.NewCTR(block, derive(ivTag, aes.BlockSize)),
			mac:    hmac.New(sha256.New, derive(macTag, sha256.Size)),
		}, nil
	}
	return nil, fmt.Errorf("server-sig-algs probe: unknown cipher %q", name)
}

// readIdent reads the server's identification string. RFC 4253 section 4.2
// lets a server send other lines first.
func (c *sigAlgsConn) readIdent() ([]byte, error) {
	for range sigAlgsMaxPreamble {
		var line []byte
		for {
			b, err := c.r.ReadByte()
			if err != nil {
				return nil, err
			}
			if b == '\n' {
				break
			}
			if line = append(line, b); len(line) > maxServerVersionLen {
				return nil, errors.New("server-sig-algs probe: identification line too long")
			}
		}
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if bytes.HasPrefix(line, []byte("SSH-")) {
			return line, nil
		}
	}
	return nil, errors.New("server-sig-algs probe: no identification string")
}

// read returns the payload of the next packet that belongs to the handshake.
func (c *sigAlgsConn) read() ([]byte, error) {
	for {
		var payload []byte
		var err error
		if c.in != nil {
			payload, err = c.in.read(c.r, c.recvSeq)
		} else {
			payload, err = sigAlgsReadPlain(c.r)
		}
		if err != nil {
			return nil, err
		}
		c.recvSeq++
		if len(payload) == 0 {
			return nil, errors.New("server-sig-algs probe: empty packet")
		}
		switch payload[0] {
		case sigAlgsMsgDisconnect:
			return nil, errors.New("server-sig-algs probe: the target disconnected")
		case sigAlgsMsgIgnore, sigAlgsMsgUnimplemented, sigAlgsMsgDebug:
			continue
		}
		return payload, nil
	}
}

// write sends one packet.
func (c *sigAlgsConn) write(payload []byte) error {
	var err error
	if c.out != nil {
		err = c.out.write(c.w, c.sendSeq, payload)
	} else {
		_, err = c.w.Write(sigAlgsFrame(payload, 8, true))
	}
	c.sendSeq++
	return err
}

// sigAlgsFrame wraps payload into the binary packet of RFC 4253 section 6.
// The padding makes the packet a multiple of blockSize; lengthCounts says
// whether the length field is part of what is padded, which it is unless the
// cipher leaves it in the clear.
func sigAlgsFrame(payload []byte, blockSize int, lengthCounts bool) []byte {
	padded := 1 + len(payload)
	if lengthCounts {
		padded += 4
	}
	padding := blockSize - padded%blockSize
	if padding < 4 {
		padding += blockSize
	}
	packet := make([]byte, 4, 5+len(payload)+padding)
	binary.BigEndian.PutUint32(packet, uint32(1+len(payload)+padding))
	packet = append(packet, byte(padding))
	packet = append(packet, payload...)
	packet = append(packet, make([]byte, padding)...)
	_, _ = rand.Read(packet[len(packet)-padding:])
	return packet
}

// sigAlgsUnframe returns the payload of a packet body, which starts at the
// padding length.
func sigAlgsUnframe(body []byte) ([]byte, error) {
	if len(body) < 1 || int(body[0])+1 > len(body) {
		return nil, errors.New("server-sig-algs probe: malformed packet")
	}
	return body[1 : len(body)-int(body[0])], nil
}

// sigAlgsPacketLength checks a length field before anything is allocated for
// it.
func sigAlgsPacketLength(field []byte, blockSize int, lengthCounts bool) (int, error) {
	length := int(binary.BigEndian.Uint32(field))
	padded := length
	if lengthCounts {
		padded += 4
	}
	if length < 5 || length > sigAlgsMaxPacket || padded%blockSize != 0 {
		return 0, errors.New("server-sig-algs probe: invalid packet length")
	}
	return length, nil
}

// sigAlgsReadPlain reads a packet sent before the keys are in place.
func sigAlgsReadPlain(r io.Reader) ([]byte, error) {
	var field [4]byte
	if _, err := io.ReadFull(r, field[:]); err != nil {
		return nil, err
	}
	// Before the keys are in place the block size is 8, but not every server
	// pads to it, and nothing depends on it here.
	length, err := sigAlgsPacketLength(field[:], 1, false)
	if err != nil {
		return nil, err
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return sigAlgsUnframe(body)
}

// sigAlgsGCM is AES-GCM as RFC 5647 and OpenSSH use it: the length field is
// authenticated but not encrypted, and the nonce counts the packets.
type sigAlgsGCM struct {
	aead cipher.AEAD
	iv   []byte
}

func (g *sigAlgsGCM) next() {
	for i := len(g.iv) - 1; i >= 4; i-- {
		if g.iv[i]++; g.iv[i] != 0 {
			return
		}
	}
}

func (g *sigAlgsGCM) read(r io.Reader, _ uint32) ([]byte, error) {
	var field [4]byte
	if _, err := io.ReadFull(r, field[:]); err != nil {
		return nil, err
	}
	length, err := sigAlgsPacketLength(field[:], aes.BlockSize, false)
	if err != nil {
		return nil, err
	}
	sealed := make([]byte, length+g.aead.Overhead())
	if _, err := io.ReadFull(r, sealed); err != nil {
		return nil, err
	}
	body, err := g.aead.Open(sealed[:0], g.iv, sealed, field[:])
	if err != nil {
		return nil, err
	}
	g.next()
	return sigAlgsUnframe(body)
}

func (g *sigAlgsGCM) write(w io.Writer, _ uint32, payload []byte) error {
	packet := sigAlgsFrame(payload, aes.BlockSize, false)
	sealed := g.aead.Seal(nil, g.iv, packet[4:], packet[:4])
	g.next()
	_, err := w.Write(append(packet[:4:4], sealed...))
	return err
}

// sigAlgsCTR is AES in counter mode with hmac-sha2-256 as RFC 4253 section 6
// lays it out: the whole packet is encrypted and the MAC covers the sequence
// number and the packet in the clear.
type sigAlgsCTR struct {
	stream cipher.Stream
	mac    hash.Hash
}

func (s *sigAlgsCTR) sum(seq uint32, packet []byte) []byte {
	s.mac.Reset()
	_ = binary.Write(s.mac, binary.BigEndian, seq)
	s.mac.Write(packet)
	return s.mac.Sum(nil)
}

func (s *sigAlgsCTR) read(r io.Reader, seq uint32) ([]byte, error) {
	first := make([]byte, aes.BlockSize)
	if _, err := io.ReadFull(r, first); err != nil {
		return nil, err
	}
	s.stream.XORKeyStream(first, first)
	length, err := sigAlgsPacketLength(first[:4], aes.BlockSize, true)
	if err != nil {
		return nil, err
	}
	packet := make([]byte, 4+length)
	copy(packet, first)
	if _, err := io.ReadFull(r, packet[len(first):]); err != nil {
		return nil, err
	}
	s.stream.XORKeyStream(packet[len(first):], packet[len(first):])
	tag := make([]byte, s.mac.Size())
	if _, err := io.ReadFull(r, tag); err != nil {
		return nil, err
	}
	if !hmac.Equal(tag, s.sum(seq, packet)) {
		return nil, errors.New("server-sig-algs probe: MAC failure")
	}
	return sigAlgsUnframe(packet[4:])
}

func (s *sigAlgsCTR) write(w io.Writer, seq uint32, payload []byte) error {
	packet := sigAlgsFrame(payload, aes.BlockSize, true)
	tag := s.sum(seq, packet)
	s.stream.XORKeyStream(packet, packet)
	_, err := w.Write(append(packet, tag...))
	return err
}
