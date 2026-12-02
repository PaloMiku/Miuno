/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
)

// The sizes of the pieces of the message of the push.
const (
	// saltLength is the size of the salt of the message.
	saltLength = 16
	// keyLength is the size of the key of the message.
	keyLength = 16
	// nonceLength is the size of the nonce of the message.
	nonceLength = 12
	// tagLength is the size of the tag of the message.
	tagLength = 16
	// recordSize is the size of a record of the message.
	recordSize = 4096
	// publicKeyLength is the size of the point of the curve.
	publicKeyLength = 65
	// paddingLength is the size of the padding of a record.
	paddingLength = 1
)

// The names of the pieces of the message of the push.
const (
	// contextInfo is the name of the piece of the key of the message.
	contextInfo = "WebPush: info\x00"
	// keyInfo is the name of the piece of the key of the cipher.
	keyInfo = "Content-Encoding: aes128gcm\x00"
	// nonceInfo is the name of the piece of the nonce of the cipher.
	nonceInfo = "Content-Encoding: nonce\x00"
)

// Encrypt writes the message of the push for a browser.
//
// The rules are the ones of the library of the push notifications of the web:
// the message is written with the cipher of the Galois counter of 128 bits,
// and the key of it is the one that the browser and the instance agree on.
func Encrypt(subscription Subscription, payload []byte) ([]byte, error) {
	auth, err := base64.RawURLEncoding.DecodeString(subscription.Auth)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the secret of the subscription: %w", err)
	}
	receiver, err := base64.RawURLEncoding.DecodeString(subscription.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the key of the subscription: %w", err)
	}
	if len(receiver) != publicKeyLength {
		return nil, fmt.Errorf("webpush: the key of the subscription is of %d bytes, want %d",
			len(receiver), publicKeyLength)
	}

	remote, err := ecdh.P256().NewPublicKey(receiver)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the key of the subscription: %w", err)
	}

	ephemeral, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("webpush: make the key of the message: %w", err)
	}

	secret, err := ephemeral.ECDH(remote)
	if err != nil {
		return nil, fmt.Errorf("webpush: agree on the key of the message: %w", err)
	}

	sender := ephemeral.PublicKey().Bytes()

	context := make([]byte, 0, len(contextInfo)+len(receiver)+len(sender))
	context = append(context, contextInfo...)
	context = append(context, receiver...)
	context = append(context, sender...)

	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("webpush: make the salt of the message: %w", err)
	}

	prk := hkdf(auth, secret, context, sha256.Size)
	key := hkdf(salt, prk, []byte(keyInfo), keyLength)
	nonce := hkdf(salt, prk, []byte(nonceInfo), nonceLength)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("webpush: make the cipher of the message: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("webpush: make the cipher of the message: %w", err)
	}

	// The head of the message holds the salt, the size of a record and the
	// point of the curve of the instance.
	out := make([]byte, 0, saltLength+4+1+len(sender)+len(payload)+paddingLength+tagLength)
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, byte(len(sender)))
	out = append(out, sender...)

	// The message is written in records, and the last one ends with the
	// padding of the last record.
	for start := 0; ; {
		end := start + recordSize - tagLength - paddingLength
		last := end >= len(payload)

		record := payload[start:min(end, len(payload))]
		padding := []byte{0x01}
		if last {
			padding[0] = 0x02
		}

		plain := make([]byte, 0, len(record)+len(padding))
		plain = append(plain, record...)
		plain = append(plain, padding...)

		out = gcm.Seal(out, nonceOf(nonce, uint64(start/(recordSize-tagLength-paddingLength))), plain, nil)

		if last {
			break
		}
		start = end
	}

	return out, nil
}

// Decrypt reads the message of the push.
//
// The rules are the ones of the library of the push notifications of the web:
// the message is read with the cipher of the Galois counter of 128 bits, and
// the key of it is the one that the browser and the instance agree on.
//
// The browser holds the private key of the curve, and the port needs it only
// to read the messages of the tests, for the browser reads the messages of the
// push itself.
func Decrypt(subscription Subscription, browserKey []byte, message []byte) ([]byte, error) {
	auth, err := base64.RawURLEncoding.DecodeString(subscription.Auth)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the secret of the subscription: %w", err)
	}
	receiver, err := base64.RawURLEncoding.DecodeString(subscription.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the key of the subscription: %w", err)
	}
	if len(receiver) != publicKeyLength {
		return nil, fmt.Errorf("webpush: the key of the subscription is of %d bytes, want %d",
			len(receiver), publicKeyLength)
	}

	if len(message) < saltLength+4+1 {
		return nil, fmt.Errorf("webpush: the message is of %d bytes, want the head of it", len(message))
	}

	salt := message[:saltLength]
	size := binary.BigEndian.Uint32(message[saltLength : saltLength+4])
	length := int(message[saltLength+4])
	if len(message) < saltLength+4+1+length {
		return nil, fmt.Errorf("webpush: the message is of %d bytes, want the head of it", len(message))
	}

	sender := message[saltLength+5 : saltLength+5+length]
	body := message[saltLength+5+length:]

	senderKey, err := ecdh.P256().NewPublicKey(sender)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the key of the instance: %w", err)
	}

	private, err := ecdh.P256().NewPrivateKey(browserKey)
	if err != nil {
		return nil, fmt.Errorf("webpush: read the key of the browser: %w", err)
	}

	secret, err := private.ECDH(senderKey)
	if err != nil {
		return nil, fmt.Errorf("webpush: agree on the key of the message: %w", err)
	}

	context := make([]byte, 0, len(contextInfo)+len(receiver)+len(sender))
	context = append(context, contextInfo...)
	context = append(context, receiver...)
	context = append(context, sender...)

	prk := hkdf(auth, secret, context, sha256.Size)
	key := hkdf(salt, prk, []byte(keyInfo), keyLength)
	nonce := hkdf(salt, prk, []byte(nonceInfo), nonceLength)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("webpush: make the cipher of the message: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("webpush: make the cipher of the message: %w", err)
	}

	out := []byte{}
	for counter := uint64(0); len(body) > 0; counter++ {
		size := int(size)
		if size > len(body) {
			size = len(body)
		}
		if size <= tagLength {
			return nil, fmt.Errorf("webpush: the message holds a record of %d bytes, want more than %d", size, tagLength)
		}

		plain, err := gcm.Open(nil, nonceOf(nonce, counter), body[:size], nil)
		if err != nil {
			return nil, fmt.Errorf("webpush: read the message: %w", err)
		}

		out = append(out, plain[:len(plain)-paddingLength]...)
		body = body[size:]
	}

	return out, nil
}

// nonceOf returns the nonce of a record of the message.
//
// The rules are the ones of the library of the push notifications of the web:
// the number of the record is written into the last six bytes of the nonce.
func nonceOf(nonce []byte, counter uint64) []byte {
	out := make([]byte, len(nonce))
	copy(out, nonce)

	// The number of the record is written into the last six bytes of the
	// nonce, the way the library of the push notifications of the web writes
	// it.
	value := uint64(0)
	for i := len(out) - 6; i < len(out); i++ {
		value = value<<8 | uint64(out[i])
	}

	value ^= counter

	for i := len(out) - 1; i >= len(out)-6; i-- {
		out[i] = byte(value)
		value >>= 8
	}

	return out
}

// hkdf writes the key of a piece of the message of the push.
//
// The rules are the ones of the library of the push notifications of the web,
// which uses the derivation of the key of the standard of the internet, with
// the hash of the second order of the standard.
func hkdf(salt, ikm, info []byte, length int) []byte {
	mac := hmac.New(sha256.New, salt)
	mac.Write(ikm)
	prk := mac.Sum(nil)

	out := []byte{}
	block := []byte{}
	for counter := byte(1); len(out) < length; counter++ {
		mac := hmac.New(sha256.New, prk)
		mac.Write(block)
		mac.Write(info)
		mac.Write([]byte{counter})
		block = mac.Sum(nil)
		out = append(out, block...)
	}

	return out[:length]
}
